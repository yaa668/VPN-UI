# VPN-UI 统一程序包安装

## 适用范围

统一安装包名称为 `vpn-ui.tar.gz`，同时包含 Linux AMD64（x86_64）和 ARM64（aarch64）所需的预编译面板程序及对应 Xray 运行文件。安装器会自动识别服务器 CPU 架构，不需要在服务器安装 Go 编译工具。

当前安装器支持 Ubuntu / Debian 64 位系统。

## 下载并解压

从 GitHub Releases 下载 `vpn-ui.tar.gz`，上传到服务器后执行：

```bash
cd /root
tar -xzf vpn-ui.tar.gz
cd vpn-ui
bash deploy.sh
```

也可以直接执行安装器：

```bash
bash install.sh
```

首次安装会交互要求设置：

- 面板端口
- 后台 URL 根路径，例如 `/vpnui/`
- 管理员用户名
- 管理员密码（至少 6 位，输入时不回显）

安装器会自动检测 AMD64 / ARM64，并使用程序包内对应架构的预编译文件。随后安装 Libreswan、xl2tpd、PPP 和网络工具，创建 systemd 服务，并迁移/保留现有 x-ui 数据库。

## 非交互安装

```bash
bash deploy.sh --port 2053 --base-path /vpnui/ --username vpnadmin --password '请替换为强密码'
```

注意：命令行参数中的密码可能短暂出现在进程列表中；优先使用交互式安装输入密码。

## 从源码安装

如果使用的是 Git 仓库源码而不是统一程序包，目录中没有 `dist/linux-amd64` 或 `dist/linux-arm64` 预编译文件，安装器会自动回退到源码编译模式，并下载对应架构的上游 Xray 运行资源。该模式需要服务器能够安装 Go 编译工具。

## 升级

将新版本统一程序包上传并解压后，在新目录执行：

```bash
bash deploy.sh --upgrade
```

安装后也可通过原版 `x-ui` 管理菜单升级。安装器会在服务器保留源码副本于 `/usr/local/x-ui/source`，供面板菜单调用自定义升级脚本。升级前自动备份 `/etc/x-ui/x-ui.db` 至 `/root/vpn-ui-backups/`，不主动删除数据库。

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

- 安装器不会自动创建 VPN 入站。首次登录后台后，在“入站列表”添加 L2TP 或 IKEv2 入站，并直接填写对应用户名及密码/PSK。L2TP 用户名和密码必填，不限制长度及字符类型；默认使用普通 L2TP，不需要 IPsec 共享密钥，若启用 IPsec 才需填写 PSK。IKEv2 用户名和 PSK 在对应入站中设置；服务器地址和 Remote ID 仍在“VPN 协议管理”的服务器参数中配置。保存入站后会自动同步认证配置和服务；面板每次启动也会重新应用已启用的 VPN 配置。
- 用户流量采集、在线会话的真实数据关联及 iOS/Android 设备实测仍需在后续测试阶段完成。界面不会把未采集的数据伪装成真实统计。
- PPTP 和 OpenVPN 不在本项目范围内。

## Unified VPN inbound entries

After installation, open **Inbound List → Add Inbound**:

- Select **L2TP** to create the system VPN listener. Its UDP port defaults to 1701 and can be changed. Enter the L2TP username and password directly in the inbound editor. Plain L2TP is the default and does not use an IPsec shared key; traffic is not encrypted at the VPN layer. Optionally enable IPsec and set a PSK to encrypt the tunnel. The selected port is applied to xl2tpd and, when IPsec is enabled, the Libreswan L2TP transport selector.
- Select **IKEv2/IPSec PSK** to create the native mobile VPN listener. Enter the username and per-inbound PSK in the inbound editor. UDP 500 and UDP 4500 (NAT-T) are required; the inbound list displays 500 as the primary port.
- The same list supports edit, enable/disable and delete. VPN entries are stored in the inbound table but are excluded from the Xray configuration generator.
- Only one L2TP entry and one IKEv2 entry can exist at a time. L2TP username/password and IKEv2 username/PSK are stored encrypted and configured in the inbound editor. Existing legacy VPN user records remain supported for backward compatibility. IKEv2 server identity and server address remain managed in the VPN Protocol Management page.
- For custom L2TP ports, also allow that UDP port in the cloud provider security group. Native phone L2TP clients commonly assume UDP 1701, so keep the default for built-in mobile VPN clients.


### IPsec 后端迁移说明

新版安装器将 IPsec 服务端从 strongSwan 迁移到 Debian 12 官方仓库中的 Libreswan，以采用 hwdsl2/setup-ipsec-vpn 使用的 Libreswan + xl2tpd + PPP 技术组合。迁移前会将原有 `/etc/ipsec.conf`、`/etc/ipsec.secrets` 和 `/etc/ipsec.d` 备份到 `/root/vpn-ui-backups/`，再移除冲突的 strongSwan 服务包。VPN-UI 数据库、入站账号、面板登录信息和 Xray 配置不会因此清空。

请注意：迁移会切换 IPsec 服务端实现。已有 IKEv2 客户端需要使用当前面板导出的 PSK 参数重新连接验证；不要在未备份的情况下手动删除服务器上的 IPsec 配置。
