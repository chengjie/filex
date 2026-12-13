# 团队动态 / Team activity

独立 WASM + UI 应用。界面、分组文案、搜索、分页追加、失败重试、新动态提示、展开和浏览位置均在应用中维护。宿主只保留 `activity_list` 实时授权投影，以及通用的文件打开/缩略图桥接；不按团队动态名称分派。

在仓库根目录安装 pnpm 依赖后执行以下命令。

```sh
bash scripts/build-filexnas-team-activity.sh bin/team-activity
```

在具有 FilexNAS 通用文件桥接扩展的宿主中，通过应用手工升级同时上传输出的 `filex-app.json`、`team-activity.wasm`、`ui.zip`。这是三件套，无需重新打包宿主。UI 引用现有 core 公共 CSS 和文件图标源码，构建时一起打包；系统颜色、圆角、字体、间距和深浅模式由桥接实时同步，不新增主题变量。iframe 不继承宿主页面任意自定义 CSS 选择器；系统主题变量仍同步。

应用保留 `activity:read`，迁移时新增标准 `ui` 和只读 `files:read` 应用能力；不申请 `files:write`，不改变账号、组、目录 ACL。文件浮层复用原查看器，保存仍按原用户权限执行；本应用不会代用户保存文件。匿名、撤权、租户/root 边界仍由服务端校验。

0.4.x 需要首次部署通用桥接宿主；之后界面和业务变更通过应用升级。底层授权、原预览器或新桥接能力变更仍需要宿主更新。回退到迁移前宿主时须同时恢复应用 0.3.0，不覆盖数据库。不要把本应用宣称为兼容未经适配的上游宿主。

沿用仓库 MIT 和第三方通知。


安装 Playwright 对应的浏览器后，可用真实滚轮操作检查滚动区域。

```bash
node scripts/test-team-activity-scroll.mjs
node scripts/test-team-activity-scroll.mjs webkit
```

实际应用还需验证滚轮到达底部触发追加，以及浮层关闭后位置不变；程序 scrollTo 不能替代真实滚轮验收。
