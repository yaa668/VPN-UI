# VPN-UI 上传服务器后一键安装

## 适用范围

首期安装器面向 Ubuntu / Debian 64 位服务器，支持 amd64 和 arm64。安装时会从原版 x-ui 0.3.2 发布包获取对应架构的 Xray 与 Geo 数据，并在服务器上编译 VPN-UI 面板。

## 上传源码

将仓库完整源码目录上传到服务器，例如：

```bash
/root/VPN-UI/
```

不要只上传 `install.sh`；安装需要完整 Go 源码、前端资源和配置文件。

## 一键安装

```bash
cd /root/VPN-UI
bash install.sh
```

首次安装会交互要求设置：

- 面板端口
- 后台 URL 根路径，例如 `/my-panel/`
- 管理员用户名
- 管理员密码（至少 12 位，输入时不回显）

安装器会安装 Go 编译工具、strongSwan、xl2tpd、PPP 和网络工具，编译面板，下载原版 Xray 运行资源，创建 systemd 服务，并迁移/保留现有 x-ui 数据库。

## 非交互安装

```bash
bash install.sh --port 2053 --base-path /my-panel/ --username vpnadmin --password '请替换为强密码'
```

注意：命令行参数中的密码可能短暂出现在进程列表中；优先使用交互式安装输入密码。

## 升级

在上传的新源码目录中执行：

```bash
cd /root/VPN-UI
bash upgrade.sh
```

安装后也可通过原版 `x-ui` 管理菜单升级。安装器会在服务器保留源码副本于 `/usr/local/x-ui/source`，供面板菜单调用自定义升级脚本。

升级前自动备份 `/etc/x-ui/x-ui.db` 至 `/root/vpn-ui-backups/`，不主动删除数据库。

## 备份与卸载

```bash
bash /usr/local/x-ui/backup.sh
bash /usr/local/x-ui/uninstall.sh
```

默认卸载保留数据库和 VPN 配置。使用 `--purge-data` 会删除部分 VPN-UI 管理数据，请先完成备份。

## 网络放行

云厂商安全组需要按实际启用协议放行：

- 面板：安装时设置的 TCP 端口
- IPsec / IKEv2：UDP 500、4500
- L2TP：UDP 1701（仅启用 L2TP 时）

如果服务器启用了 UFW，安装器会添加上述端口规则；不会自动修改云厂商安全组。

## 当前限制

- 安装器不会自动创建 VPN 用户或启用 VPN 协议；首次登录后台后，在“VPN 协议管理”中设置服务器标识、PSK 和服务开关，再点击“应用配置”。
- 用户流量采集、在线会话的真实数据关联及 iOS/Android 设备实测仍需在后续测试阶段完成。界面不会把未采集的数据伪装成真实统计。
- PPTP 和 OpenVPN 不在本项目范围内。

## Unified VPN inbound entries

After installation, open **Inbound List → Add Inbound**:

- Select **L2TP/IPsec** to create the system VPN listener. Its UDP port defaults to 1701 and can be changed. The chosen port is applied to both xl2tpd and the strongSwan L2TP transport selector.
- Select **IKEv2/IPSec PSK** to create the native mobile VPN listener. UDP 500 and UDP 4500 (NAT-T) are required; the inbound list displays 500 as the primary port.
- The same list supports edit, enable/disable and delete. VPN entries are stored in the inbound table but are excluded from the Xray configuration generator.
- Only one L2TP entry and one IKEv2 entry can exist at a time. Create VPN users and set the L2TP shared PSK / IKEv2 server identity in the VPN Protocol Management page.
- For custom L2TP ports, also allow that UDP port in the cloud provider security group. Native phone L2TP clients commonly assume UDP 1701, so keep the default for built-in mobile VPN clients.
