# 企业微信微盘只读插件

`plugin:wedrive` / `0.1.0` 是独立运行的 Filex 存储插件。使用 Filex 现有后台安装和
存储配置表单，不修改主程序权限模型。入口为 `backend/cmd/plugin-wedrive`，实现与
隔离测试在 `backend/plugins/wedrive`。MIT 许可沿用本仓库。

## 范围

- 一个存储对应一个已授权微盘空间；支持中文/空格文件名、递归路径解析、分页目录、
  文件大小/修改时间/SHA、普通文件流式下载。
- 只实现 List / Stat / Read，不声明写入、删除、移动、目录创建、直链或原生范围读取能力。
  Filex 主机可沿用其范围读取回退，但大文件拖动/预览可能从头读取，尚未做性能验收。
- 在线微文档保留在列表中，类型记录在 `wedrive_file_type` 元数据中；下载返回明确的
  “在线微文档暂不支持”错误。没有将在线文档伪装成空文件，没有实现导出。
- 不含 NAS 落盘同步、迁移、双向同步、自动发现空间、逐员工身份/权限映射。
  Filex 的存储扫描仅更新索引，并不把远端文件持久复制到 NAS。

## 官方接口与授权

以 2026-09-23 读取的官方文档为依据：

- [微盘概述](https://developer.work.weixin.qq.com/document/path/93654)
- [获取 access_token](https://developer.work.weixin.qq.com/document/path/91039)
- [获取文件列表](https://developer.work.weixin.qq.com/document/path/93657)
- [获取文件信息](https://developer.work.weixin.qq.com/document/path/97886)
- [下载文件](https://developer.work.weixin.qq.com/document/path/97881)

管理员需要在企业微信管理后台“协作 → 微盘 → API”配置可调用接口的自建应用。
插件使用该应用的 CorpID / Secret 获取令牌，当前接口按应用授权访问，不传旧版 `userid`。
**应用有微盘 API 权限不等于能读取公司任意既有空间或员工私人文件**；拟接入的空间必须
能被这个应用的文件列表、详情和下载接口访问。实际企业的空间类型和授权仍需联调。
本插件不支持旧版依赖操作者 userid 的接口，不能用用户登录 Cookie 代替应用授权。

所有 Filex 用户访问此存储时共享该应用的上游读取身份。必须另行配置 Filex 存储的用户/
组访问范围；微盘成员权限不会自动同步，企业微信登录配置也不能代替微盘 API 配置。

## 构建

使用 backend/go.mod 指定的 Go 版本，在仓库根目录执行以下命令。

```bash
mkdir -p bin/plugins/wedrive
bash -c 'cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o ../bin/plugins/wedrive/plugin-wedrive-linux-amd64 ./cmd/plugin-wedrive'
bash -c 'cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o ../bin/plugins/wedrive/plugin-wedrive-linux-arm64 ./cmd/plugin-wedrive'
bash -c 'cd backend && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../bin/plugins/wedrive/plugin-wedrive-local ./cmd/plugin-wedrive'
```

选择 **Filex 服务端** 的 OS/架构，不是浏览器电脑的架构。Linux 产物为无 CGO 独立程序，
运行容器仍需要可用 CA 根证书和访问企业微信接口的网络环境。构建产物不提交 Git。

## 安装与配置

1. 在目标 Filex 管理后台“插件 → 安装”上传对应二进制；若该实例禁用插件，需先由管理员
   明确调整实例配置。不要直接修改已有开发/生产服务。
2. 安装运行后会显示未进行自检：插件没有虚构测试空间，需要在配置存储后验证真实授权。
3. 添加存储，选择“企业微信微盘（只读）”，填写：

   | 字段 | 含义 |
   |---|---|
   | 企业 ID | 自建应用所属企业的 CorpID |
   | 应用 Secret | 已获微盘接口授权的应用 Secret；使用密码字段，不记录到文档/日志 |
   | 微盘空间 ID | 明确获授权的 spaceid；插件根目录即该空间根目录 |

4. 保持 Filex 的存储一致性检查为默认 `enforce`。保存存储会验证目录读取和不存在路径语义。
   上游只读检查不会自动下载业务文件，保存成功不等于下载已经验收。
5. 分配 Filex 用户/组访问权限，用试点账号浏览多级目录并下载一个已知普通文件，核对文件大小
   和内容哈希。再核实在线文档提示、无权账号不可访问、上传/删除不可执行。

不要把 Secret、token、下载 URL、Cookie 或真实业务文件提交源码。管理端凭据配置沿用
Filex 原有存储配置机制；插件不会把应用身份或下载票据发给浏览器。

## 异常与边界

- 令牌按实例缓存，提前刷新；远端返回无效/过期令牌时仅重试一次。其他权限/限流错误直接
  失败，返回接口名和错误码；不转发可能含凭据的远端 errmsg、URL 或完整响应。
- 所有路径从当前空间的最新目录列表解析；不长期缓存 fileid。详情会再次核对空间、父目录、
  名称与状态。权限失败、分页异常、重名、非法路径和不完整响应均失败，不返回空目录冒充成功。
- 普通下载采用官方 download_url 和 Cookie，仅在插件服务端使用。只接受 HTTPS 公网地址，
  拒绝私网/回环地址和跨来源重定向；字节流检查已知长度，失败不当作完成。若服务器 DNS 返回
  代理 fake-IP（如 198.18.0.0/15），下载会被拒绝；需使用能解析到真实公网 IP 的网络环境。
- 在线文档不能用普通文件下载接口导出；当前错误是明确的功能边界。
- 不自动继承微盘权限，不承诺已有全部空间可读，不保证跨分页的远端目录原子快照。
  目录扫描期间发生重复会要求重试。大量文件/深目录的接口调用量、限流与下载速度需真实环境验证。

## 验证

```bash
bash -c 'cd backend && TMPDIR=/tmp go test -race -count=1 -cover ./plugins/wedrive'
bash -c 'cd backend && TMPDIR=/tmp go test -count=1 ./internal/plugin ./cmd/plugin-wedrive'
bash -c 'cd backend && go vet ./plugins/wedrive ./cmd/plugin-wedrive'
```

测试只使用隔离 HTTPS 假服务和 Unix socket：分页/中文路径、文件详情、下载 Cookie 与字节内容、
空文件、在线文档拒绝、路径/空间边界、撤权/移动、错误脱敏、令牌并发刷新、无进展分页、
长度异常、下载地址/重定向安全，以及真实 SDK→Filex 驱动→一致性检查的链路。
