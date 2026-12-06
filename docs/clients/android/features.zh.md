# :material-decagram: 功能

#### UI 选项

* 在通知中显示实时网络速度

#### 服务

SFA 允许你通过 ForegroundService 或 VpnService（需要 TUN 时）运行 sing-box。

#### TUN

SFA 通过 Android VpnService 提供非特权的 TUN 实现。

| TUN 入站选项            | 可用             | 备注             |
|-------------------------|------------------|------------------|
| `interface_name`        | :material-close: | 由 Android 管理  |
| `address`               | :material-check: | /                |
| `mtu`                   | :material-check: | /                |
| `auto_route`            | :material-check: | /                |
| `strict_route`          | :material-close: | 未实现           |
| `route_address`         | :material-check: | /                |
| `route_exclude_address` | :material-check: | /                |
| `stack`                       | :material-check: | /                |
| `include_interface`           | :material-close: | 无权限           |
| `exclude_interface`           | :material-close: | 无权限           |
| `include_uid`                 | :material-close: | 无权限           |
| `exclude_uid`                 | :material-close: | 无权限           |
| `include_android_user`        | :material-close: | 无权限           |
| `include_package`             | :material-check: | /                |
| `exclude_package`             | :material-check: | /                |
| `platform`                    | :material-check: | /                |

| 路由/DNS 规则选项     | 可用             | 备注                   |
|-----------------------|------------------|------------------------|
| `process_name`        | :material-close: | 无权限                 |
| `process_path`        | :material-close: | 无权限                 |
| `process_path_regex`  | :material-close: | 无权限                 |
| `package_name`        | :material-check: | /                      |
| `package_name_regex`  | :material-check: | /                      |
| `user`                | :material-close: | 使用 `package_name` 代替 |
| `user_id`             | :material-close: | 使用 `package_name` 代替 |
| `wifi_ssid`           | :material-check: | 需要精确位置权限       |
| `wifi_bssid`          | :material-check: | 需要精确位置权限       |

!!! note "Google Play 版本"

    Google Play 不允许 SFA 使用 `QUERY_ALL_PACKAGES` 权限，
    因此 Google Play 版本需要配合 Shizuku、Root 或 Xposed 才能使用分应用代理与 `package_name` 规则。

!!! note "系统 DNS"

    Android 标准系统 DNS 查询由 `netd` 代替应用发出，
    DNS 规则无法看到发起查询的应用；请将 `package_name` 配置在 `route.rules` 中。

### 覆盖

使用平台特定的值覆盖配置文件中的配置项。

#### 分应用代理

SFA 允许你在图形界面中选择需要代理或绕过的 Android 应用列表，
以覆盖 `include_package` 和 `exclude_package` 配置项。

特别地，选择器还提供「中国应用」扫描功能，为中国用户提供绕过无需代理的应用的出色体验。
具体来说，通过 dex 类路径等方式扫描中国应用或 SDK 特征，几乎不会出现漏报。

!!! warning "Lockdown"

    分应用代理不能与系统的「始终开启的 VPN」及「屏蔽未使用 VPN 的所有连接」（Lockdown）同时使用，
    因为 Android 会阻止被排除在 VPN 之外的应用访问网络。
    请改为在 `route.rules` 中使用 `package_name` 绕过应用，并将其路由到 `direct` 出站。

### 杂项

* 工作目录位于 `/sdcard/Android/data/io.nekohasekai.sfa/files`（外部文件目录）
* 崩溃日志归档在 `$working_directory/crash_reports` 下
