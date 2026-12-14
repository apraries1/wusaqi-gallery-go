# Wusaqi Gallery

图片随手上传，画廊轻松管理。

轻量自部署图片画廊与随机图 API，适合 NAS、本机电脑和小型 VPS。Go + SQLite 为唯一常驻应用服务，图片处理使用按需启动的 Pillow 子进程。

## 核心功能

- 自适应宽屏瀑布流、标签筛选、灯箱与手机导航；亮暗/跟随系统主题、上下悬浮按钮。
- 多选、拖放、粘贴上传；分块续传、校验、失败重试与后台处理。
- 原图、压缩图、缩略图链接与随机图 API；私密标签、可撤销外链。
- 每日一图：全站每天固定一张，本地零点自动切换；整轮看完前不重复，管理员不喜欢可手动换下一张，另有 `/api/daily/image` 直链。
- 自动清除新图片个人元数据；已有图库可在备份后手动批量清理。
- 用户配额、批量下载与编辑、持久化图片任务、Webhook 和整站备份。
- Telegram 管理员机器人：私聊随机图、按标签取图，一次性绑定、实时撤销权限。
- 内置关于页面，可直接访问项目 GitHub 仓库与使用指南。

## 最简 Docker Compose

镜像 [stylle/wusaqi-gallery](https://hub.docker.com/r/stylle/wusaqi-gallery) 支持 `linux/amd64` / `linux/arm64`。将以下内容保存为 `compose.yaml`，或粘贴到 NAS Compose 页面，**必须修改初始密码**；无需 `.env`：

```yaml
services:
  gallery:
    image: stylle/wusaqi-gallery:latest # 可改为已发布的固定版本标签
    container_name: wusaqi-gallery     # 可省略或改名
    restart: unless-stopped
    ports:
      - "8300:80"                      # 左侧访问端口可改，右侧 80 保留
    environment:
      ADMIN_PASSWORD: "change-me-please" # 必改：首次创建管理员的密码
    volumes:
      - ./data:/data                  # 必须保留；左侧可改为专用绝对目录
```

```bash
docker compose up -d
```

打开 `http://服务器IP:8300`，使用 `admin` 和设置的初始密码登录。已有账号不会被环境变量覆盖；需要救援重置时见指南。所有图片、数据库和配置保存在 `/data`。

仓库中同一最简模板为 [docker-compose.minimal.yml](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docker-compose.minimal.yml)，使用时执行 `docker compose -f docker-compose.minimal.yml up -d`；[完整可选参数模板](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docker-compose.hub.yml) 包含健康检查与调优参数。

## 使用与维护

| 内容 | 文档 |
| --- | --- |
| 全部环境变量、上传、配额、外链与私密标签 | [使用指南](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/guide.md#配置与使用) |
| 上传中断、续传与失败恢复 | [传输说明](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/guide.md#上传断线失败与恢复) |
| 本地图库、索引维护、后台队列 | [批量处理](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/guide.md#批量处理与索引维护) |
| 旧 Python 版本迁移、升级注意事项 | [迁移指南](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/guide.md#从旧-python-版本升级) |
| Telegram 机器人配置、绑定与指令 | [机器人接入](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/guide.md#telegram-管理员机器人) |
| API、随机图与调用示例 | [接口说明](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/guide.md#api) |
| 每日一图的切换、轮播与手动换图规则 | [每日一图](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/guide.md#每日一图) |
| 开发、构建与发布 | [开发说明](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/guide.md#本地运行和验证) · [发布流程](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/release.md) |
| 内存测量方法与原始结果 | [架构与内存](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/architecture.md) |

## Telegram 管理员机器人

后台打开「Telegram 机器人」，填写独立 Bot 的 BotFather Token、开启并保存。连接成功后生成绑定码，用自己的 Telegram 账号私聊 Bot 发送完整绑定指令。

绑定管理员可发送 `/random`、`/random 风景`、`/tags`；普通用户和群聊无响应，站点账号停用/降级或解除绑定后立即失效。私密图片默认禁止发送，开启后只能明确使用 `/random 私密` 获取。

Go 进程长轮询，无需新增端口或公开图片外链。图片会上传到 Telegram，已发送的内容无法通过站点开关撤回。完整步骤、代理和文件限制见 [接入指南](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/guide.md#telegram-管理员机器人)。

## 更新与备份

升级前通过后台导出整站备份，或停容器后备份完整 `data/`。然后执行：

```bash
docker compose pull
docker compose up -d
```

保留原数据挂载。恢复备份会替换现有数据库和图片，先另做备份。旧 Python 镜像保留为 `legacy-python-20261023`，`latest` 已使用 Go 架构。

## 使用边界

内存随图片尺寸和任务变化，不承诺固定占用；`GOMEMLIMIT` 不是容器硬上限。照片元数据清理不处理画面中的人脸、地址或水印，也不能撤回已经下载的图片。

本项目采用 [MIT License](https://github.com/Stylle/wusaqi-gallery-go/blob/main/LICENSE)，允许按许可证使用、修改与分发。保留原作者和第三方许可证署名；实际部署凭据和业务数据不包含在源码或镜像中。

## 维护与验证

格式、共享组件、反向代理与平台验收见 [维护约定](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/MAINTENANCE.md)。升级前备份完整数据目录及应用密钥，保留原数据卷。

### 完整备份与恢复

新导出的 ZIP 使用格式 2，含文件清单、SHA-256 和数据库；导入验证应用标识、完整性、路径和原图存在性。旧格式及无清单历史包仍兼容，但无法提供历史不存在的校验信息。恢复保留旧数据在 data/previous-*，中断后重启服务会续接待完成计划。请先另备份当前数据，确认恢复成功后自行清理回退目录。包中包含账号与配置，请妥善保管，勿上传公开仓库。

修改密码或管理员重置密码会撤销该账号全部旧会话，需重新登录。浏览器禁止存储时可使用当前页面的内存会话，但关闭或刷新页面后需要重新验证。

容器默认先检查专用 data 挂载，再以 UID/GID 10001 启动 Go 和图片处理进程，仍使用内部端口 80。入口拒绝链接、嵌套挂载及非专用目录；NAS ACL、只读挂载或 root-squash 无法自动绕过。自定义非 root 运行时跳过初始化，需自行保证目录权限。

Webhook 测试使用当前表单，无需先保存；测试不保存、不启用配置。详见 [连接与通知测试](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/integration-tests.md)。

## 通知绑定与连接测试

Telegram 采用「Token → 保存 → 生成绑定码 → 私聊 `/bind`」统一流程，自动注册机器人菜单，无需手填 Chat ID 或发送测试消息。Webhook 支持直接测试当前表单而不保存。电报接入保留原有设置、管理员绑定及指令说明布局，状态自动刷新。详见 [配置说明](https://github.com/Stylle/wusaqi-gallery-go/blob/main/docs/integration-tests.md)。


## 随机图访问与接口复制

开启“允许站点公开访问”后，游客可直接获取公开随机图，不需要登录或 Token；不再需要单独开启随机图开关。公开请求仍受图片外链总开关、标签外链规则和私密标签限制。

随机图页面可复制当前访问域名和端口组成的完整接口，自动附带当前标签与原图/压缩图选择。登录用户可复制个人只读取图 Token 链接，也可复制不带 Token 的公开接口。个人 Token 不能登录、上传、修改设置或读取私密图片；修改密码后失效，账号停用期间不可用。请勿公开分享个人链接。

登录用户在画廊右键菜单、上传结果和随机图中复制单张图片时，使用带本人只读取图 Token 的链接，不依赖站点公开访问或公开外链开关。原图、压缩图和缩略图分别保留对应版本；缺失版本不伪造链接，私密标签不生成个人外链。游客仍遵守公开访问及标签外链规则。
