package web

import "embed"

// FS 内嵌管理后台前端资源，编译后单二进制即可运行。
//
//go:embed index.html app.js style.css vendor
var FS embed.FS
