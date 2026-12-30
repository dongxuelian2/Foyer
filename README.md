# 映前 Foyer 0.1

面向 Windows x64 的 PotPlayer 选片与播放工具。解压后运行 Foyer.exe，界面会在默认浏览器中打开。程序只监听本机回环地址，播放交给已经安装的 PotPlayer。首次运行会查找常见安装目录，便携版可在「偏好设置」中指定路径。

[下载 Windows x64 便携包（2.84 MiB）](https://github.com/dongxuelian2/Foyer/raw/refs/heads/main/dist/Foyer-0.1-Windows-x64.zip) · [校验值](dist/SHA256SUMS) · [源码](src/)

![映前放映厅界面](docs/Foyer.png)

## 第一次看电影

- 已有视频时，选「添加影片 → 扫描文件夹」，或把视频文件拖到 Foyer.exe 图标上。文件夹按次扫描，最多 5,000 个文件，不持续监视。单个文件也可以直接粘贴绝对路径。
- 想找片时，按 / 聚焦搜索。输入中文片名即可筛选本机和推荐片，或点击下方平台名称在其站内搜索。回车搜索 Internet Archive 的 feature_films 长片馆藏，英文原名更易命中。三个推荐条目来自该站，应用包只含条目标识。
- 已有 HTTPS 视频直链时，在「添加影片」粘贴。链接路径应以 .mp4、.mkv 等视频扩展名结尾，可以带查询参数。普通网页、需要登录或 DRM 的内容请在对应平台内观看。
- 点「播放」直接发给 PotPlayer。点「下载」保存到用户目录下的 Videos/Foyer 或自选文件夹。最多并行三项，下载过程中关闭页面仍会继续，取消或失败会清理本次临时文件。暂不支持断点续传。移除条目保留原文件。
- 点击影片行切换顶部选片。想看、最近打开、手动选择的字幕与版本会保存在本机。播放历史记录发起时间，精确续播由 PotPlayer 的记忆播放位置功能处理。
- 影评页默认折叠馆藏评论。豆瓣和 Letterboxd 入口按片名打开外部搜索。外站内容与访问条件由各服务决定。

## 一次设好

字幕自动匹配同名文件及带后缀的文件，如「影片.mkv」旁的「影片.chs.ass」。支持同目录、Subs、Subtitles 和 字幕 子目录，格式支持 SRT、ASS、SSA、VTT。选择「版本与字幕」可手动改用本地文件或 HTTPS 字幕直链。在线自动匹配范围限于同一档案条目的外挂字幕，不做翻译与时间轴校准。内封字幕、音轨及解码设置由 PotPlayer 处理。

「偏好设置」可选简中、繁中、中英双语、英文，或交给播放器。在线版本优先 MP4、高分辨率或小文件，根据馆藏元数据排序。夜间预设（22:00 至 07:00）优先于文件名匹配的 4K 预设，两者优先于默认预设。都要填写已存在的 PotPlayer 配置名，留空沿用现有设置。预设参数的实际行为取决于本机播放器版本。

## 数据与退出

- 片库、路径、视频和字幕链接、偏好以及下载的字幕缓存保存在 %APPDATA%\\Foyer。含访问参数的链接也会按原文保存，请勿分享该目录。运行时的本地会话文件位于 %LOCALAPPDATA%\\Foyer。
- 关闭页面且没有下载任务后，约三分钟退出。浏览器长时间冻结标签页后若提示会话失效，双击程序重新打开。没有安装服务或写入开机启动项。
- 文件选择框调用 Windows PowerShell 和系统自带的 Windows Forms。如果系统策略禁用了它们，可以直接粘贴文件路径。
- 这是未经数字签名的原型。已做跨平台核心测试、Linux 浏览器界面测试和 Windows x64 交叉编译。在线接口使用模拟响应测试，Windows 文件对话框、PotPlayer 实际播放及各站点实时可达性待实机确认。

## 从源码构建

src 目录只使用 Go 标准库，构建版本 Go 1.25.5。Windows PowerShell 中进入 src，执行

```powershell
go test ./...
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ..\Foyer.exe .
```

## 界面测试

在装有 Go、Python、Playwright 和 Chromium 的 Linux 环境中，从仓库根目录运行 `python3 tests/ui_smoke.py`。使用已有的 Chromium 时可通过 `CHROMIUM_PATH` 指定程序路径。测试在临时目录中启动本地服务，检查影片导入、字幕选择、想看列表、偏好、搜索及窄屏布局。

参考资料见[Internet Archive 元数据](https://archive.org/developers/md-read.html) · [馆藏检索](https://archive.org/advancedsearch.php) · [PotPlayer 命令行](https://potplayer.org/zixun/358.html)
