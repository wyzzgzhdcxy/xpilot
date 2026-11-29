// mktar —— 把一个目录打包成 tar.gz，并写好 Unix 权限位。
//
// 用法：
//
//	go run ./tools/mktar -out dist/xpilot-linux-amd64.tar.gz -dir staging -prefix xpilot-linux-amd64 -exec xpilot
//
// 为什么不用系统自带的 tar：
// Windows 自带的 bsdtar 打包出来的文件权限位一律是 0666，没有可执行位，
// 而且没有 --mode 选项可以改。产物传到 Linux 上还得手动 chmod +x，
// 脚本化部署就断在这里。archive/tar 可以直接写权限位，一步到位。
//
// 输出是可复现的：条目按相对路径排序，时间戳与 uid/gid 归零，
// 同一份输入每次打出来的包字节完全一致，方便校验与比对。
package main

import (
	"archive/tar"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// epoch 是写进归档的固定时间戳。归零是为了让同样的输入打出同样的字节。
var epoch = time.Unix(0, 0)

// modeExec / modeFile / modeDir 是写进归档的权限位。
const (
	modeExec = 0o755
	modeFile = 0o644
	modeDir  = 0o755
)

func main() {
	out := flag.String("out", "", "输出 tar.gz 路径（必填）")
	dir := flag.String("dir", "", "要打包的目录（必填）")
	prefix := flag.String("prefix", "", "归档内的顶层目录名（必填）")
	execName := flag.String("exec", "", "标记为可执行（0755）的文件名；*.sh 一律按可执行处理")
	flag.Parse()

	if *out == "" || *dir == "" || *prefix == "" {
		fmt.Fprintln(os.Stderr, "用法: go run ./tools/mktar -out <archive.tar.gz> -dir <staging> -prefix <name> [-exec <file>]")
		os.Exit(2)
	}
	if err := pack(*out, *dir, *prefix, *execName); err != nil {
		fmt.Fprintf(os.Stderr, "打包失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("已打包: %s\n", *out)
}

// pack 把 dir 下的内容打包成 out（tar.gz），归档内路径统一挂在 prefix 下。
func pack(out, dir, prefix, execName string) error {
	entries, err := collect(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewWriterLevel(f, gzip.DefaultCompression)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gz)

	for _, e := range entries {
		hdr := &tar.Header{
			Name:    prefix + "/" + filepath.ToSlash(e.rel),
			ModTime: epoch,
			Uid:     0,
			Gid:     0,
			Uname:   "root",
			Gname:   "root",
			Format:  tar.FormatPAX,
		}
		if e.isDir {
			hdr.Typeflag = tar.TypeDir
			hdr.Name += "/"
			hdr.Mode = modeDir
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			continue
		}
		hdr.Typeflag = tar.TypeReg
		hdr.Size = e.info.Size()
		hdr.Mode = modeFile
		base := filepath.Base(e.rel)
		if base == execName || strings.HasSuffix(base, ".sh") {
			hdr.Mode = modeExec
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if err := copyFile(tw, e.abs); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// entry 是归档里的一个条目。
type entry struct {
	rel   string // 相对打包根目录的路径
	abs   string // 本地绝对路径
	info  os.FileInfo
	isDir bool
}

// collect 收集打包根目录下的全部条目，并按相对路径排序（保证可复现）。
func collect(dir string) ([]entry, error) {
	var entries []entry
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil // 打包根目录本身不进归档
		}
		entries = append(entries, entry{rel: rel, abs: path, info: info, isDir: info.IsDir()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].rel < entries[j].rel })
	return entries, nil
}

// copyFile 把本地文件内容写进归档。
func copyFile(w io.Writer, path string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	_, err = io.Copy(w, src)
	return err
}
