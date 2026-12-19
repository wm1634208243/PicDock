package app

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/wm1634208243/PicDock/docs"
	picgoplugin "github.com/wm1634208243/PicDock/picgo-plugin-picdock"
)

func (s *Server) downloadPicGoPlugin(w http.ResponseWriter, r *http.Request) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	prefix := "picgo-plugin-picdock/"

	for _, name := range []string{"package.json", "index.js"} {
		data, err := fs.ReadFile(picgoplugin.Files, name)
		if err != nil {
			return err
		}
		fw, err := zw.Create(prefix + name)
		if err != nil {
			return err
		}
		if _, err := fw.Write(data); err != nil {
			return err
		}
	}

	// Include a ready-to-follow README pre-filled with this server's PUBLIC_URL.
	readme := fmt.Sprintf(`PicDock PicGo Plugin (picgo-plugin-picdock)
===========================================

安装步骤：
1. 解压本压缩包，得到 picgo-plugin-picdock 文件夹。
2. 打开 PicGo 桌面端 → 插件设置 → 导入本地插件，选择解压后的 picgo-plugin-picdock 文件夹。
3. 在「图床设置 → PicDock」中填写：
   - Server URL: %s
   - Token: 在 PicDock 管理后台「上传凭证」中创建并复制
   - Storage ID（可选）: 留空则使用默认存储或凭证绑定的存储

PicGo-Core CLI：
  picgo install /path/to/picgo-plugin-picdock
`, s.cfg.PublicURL)

	if fw, err := zw.Create(prefix + "README.txt"); err == nil {
		_, _ = fw.Write([]byte(readme))
	}

	if err := zw.Close(); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="picgo-plugin-picdock.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	_, err := w.Write(buf.Bytes())
	return err
}

func (s *Server) serveThemeDocs(w http.ResponseWriter, r *http.Request) error {
	lang := r.URL.Query().Get("lang")
	file := "theme-development.md"
	if lang == "en" {
		file = "theme-development.en.md"
	}
	data, err := fs.ReadFile(docs.Files, file)
	if err != nil {
		return problem(404, "doc_not_found", "未找到对应文档")
	}
	return respond(w, 200, map[string]string{
		"lang":     map[bool]string{true: "en", false: "zh"}[lang == "en"],
		"filename": file,
		"content":  string(data),
	})
}
