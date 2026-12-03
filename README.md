# 缺氧资源查看器

一个使用 Go 本地窗口渲染的资源浏览工具。不再启动 HTTP 服务，也不再通过浏览器查看图片。

## 资源准备
使用**AssetRipper** 工具将缺氧资源导出后, 将原资源路径Assets/Texture2D放到当前目录，并将 `texture2d_tag.json` 放到当前目录下即可. 也可以打开工具自行选择

## 运行

```bash
go run .
```

默认会自动加载当前目录下的：

```text
Texture2D/
texture2d_tag.json
```

如果默认资源不存在，窗口会显示配置界面，可以点击按钮选择图片目录和 JSON 文件。

编译单文件：

```bash
go build -o oni-viewer .
./oni-viewer
```

## 参数

```text
-default-dir    默认图片目录，默认 Texture2D
-default-json   默认 tag JSON，默认 texture2d_tag.json
-cache          缩略图缓存目录，默认使用系统用户缓存目录
-thumb          缩略图边长，默认 256
```

示例：

```bash
go run . -default-dir ./Texture2D -default-json ./texture2d_tag.json -thumb 320
```

## 界面

- 左侧：tag 导航，点击筛选，显示命中数量
- 中间：方形缩略图网格，居中裁剪预览
- 右侧：原图预览，保持原图比例
- 顶部：搜索、清除筛选、更换目录/JSON

## 操作

```text
鼠标滚轮       滚动缩略图网格
拖动右侧拉杆   滚动缩略图网格
单击 tag       单选筛选，再次点击取消
单击缩略图     选中并预览
右下角按钮     复制当前文件名到剪贴板
← / →          上一张 / 下一张
Esc            清除筛选
```

“更换目录/JSON” 会调用系统原生路径选择框：

- macOS：`osascript`
- Windows：PowerShell
- Linux：`zenity` 或 `kdialog`

如果系统对话框不可用，也可以通过启动参数指定路径。

## 中文字体

程序会优先加载系统自带的中文字体，例如 macOS 的 `Arial Unicode.ttf`。如果找不到可用中文字体，会回退到 Go 内置 ASCII 字体，窗口仍可运行，但中文可能显示为方块。

## 图形后端

默认由 Ebitengine 自动选择图形后端。如果 macOS 上 Metal 初始化失败，可尝试 OpenGL：

```bash
EBITENGINE_GRAPHICS_LIBRARY=opengl go run .
```

## 说明

- 图片只从本地目录读取，不会复制或上传
- 缩略图按需生成并缓存到磁盘
- 缩略图是方形中心裁剪；右侧预览是完整原图
- tag 词表由 `texture2d_tag.json` 决定，并按固定顺序显示
