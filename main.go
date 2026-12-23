package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"dualsub/internal/media"
	"dualsub/internal/server"
	"dualsub/internal/subtitle"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "serve":
			os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
			runServe()
			return
		case "run":
			os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
			runCLI()
			return
		case "scan":
			os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
			runScan()
			return
		case "-h", "--help", "help":
			printHelp()
			return
		}
	}
	runServe()
}

func printHelp() {
	fmt.Println(`双语字幕工具

用法:
  dualsub                         启动网页操作界面
  dualsub serve -addr :8787 -root /videos
  dualsub scan  <文件或目录>
  dualsub run   [-r] [-skip] <文件或目录...>

网页端可浏览 NAS 目录、选择文件、查看进度。扫描使用 ffprobe；MKV 优先稀疏提取字幕。也可配置在线字幕源，搜索并合并字幕。`)
}

func runServe() {
	defaultAddr := envOr("DUALSUB_ADDR", ":8787")
	addr := flag.String("addr", defaultAddr, "监听地址")
	var roots rootFlags
	flag.Var(&roots, "root", "允许浏览的根目录，可重复指定")
	flag.Parse()
	if len(roots) == 0 {
		if envRoot := strings.TrimSpace(os.Getenv("DUALSUB_ROOT")); envRoot != "" {
			for _, item := range strings.Split(envRoot, ",") {
				item = strings.TrimSpace(item)
				if item != "" {
					_ = roots.Set(item)
				}
			}
		}
	}
	if len(roots) == 0 {
		if st, err := os.Stat("/videos"); err == nil && st.IsDir() {
			roots = append(roots, "/videos")
		}
		wd, _ := os.Getwd()
		roots = append(roots, wd)
	}
	srv, err := server.New(roots)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("打开浏览器访问 http://%s\n", displayAddr(*addr))
	fmt.Printf("允许目录: %s\n", strings.Join(roots, ", "))
	go func() {
		if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
			fatal(err)
		}
	}()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
}

func runScan() {
	flag.Parse()
	if flag.NArg() == 0 {
		fatal(fmt.Errorf("请指定文件或目录"))
	}
	files, err := media.CollectVideos(flag.Args(), true)
	if err != nil {
		fatal(err)
	}
	for _, f := range files {
		probe, err := media.Probe(f)
		if err != nil {
			fmt.Printf("%s\n  错误: %v\n", f, err)
			continue
		}
		fmt.Printf("%s\n", f)
		for _, t := range probe.Tracks {
			fmt.Printf("  #%d %s %s %s\n", t.Number, t.Language, t.Codec, t.Name)
		}
		sug := subtitle.Suggest(probe.Tracks, "chs", "eng")
		fmt.Printf("  建议: %s\n", sug.Reason)
	}
}

func runCLI() {
	recursive := flag.Bool("r", false, "递归目录")
	skip := flag.Bool("skip", true, "跳过已生成文件")
	primary := flag.String("primary", "chs", "主字幕语言")
	secondary := flag.String("secondary", "eng", "副字幕语言")
	flag.Parse()
	if flag.NArg() == 0 {
		fatal(fmt.Errorf("请指定文件或目录"))
	}
	files, err := media.CollectVideos(flag.Args(), *recursive)
	if err != nil {
		fatal(err)
	}
	for i, f := range files {
		fmt.Printf("[%d/%d] %s\n", i+1, len(files), f)
		res, err := media.ProcessFile(context.Background(), f, media.Options{
			PrimaryLang:   *primary,
			SecondaryLang: *secondary,
			SkipExisting:  *skip,
		}, func(p media.FileProgress) {
			if p.Total > 0 {
				fmt.Printf("\r  %s %.0f%%", p.Message, float64(p.Read)*100/float64(p.Total))
			}
		})
		fmt.Println()
		if err != nil {
			fmt.Printf("  失败: %v\n", err)
			continue
		}
		if res.Skipped {
			fmt.Printf("  跳过: %s\n", res.Output)
		} else {
			fmt.Printf("  输出: %s\n", res.Output)
		}
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "127.0.0.1" + addr
	}
	return addr
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

type rootFlags []string

func (r *rootFlags) String() string { return strings.Join(*r, ",") }
func (r *rootFlags) Set(v string) error {
	abs, err := filepath.Abs(v)
	if err != nil {
		return err
	}
	*r = append(*r, abs)
	return nil
}
