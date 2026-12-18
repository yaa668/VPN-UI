# L2TP 性能验证与回滚

本分支为 Debian 和 Ubuntu 提供候选包。测试前记录同一手机、同一网络、同一测速节点的 SS、L2TP 下载和上传各三次，分别取中位数。一次只改变一项。请保留 SSH 连接。跨运营商、不同时间段和不同测速节点的数据不宜直接比较。

## 安装范围

在带有多协议在线统计的 VPN-UI 上，使用本次提交的 quick-install.sh 加 --l2tp-rc 和完整提交 SHA。脚本下载同一提交的候选包并校验 SHA256。专项升级保留 Xray、Geo 数据、面板配置及数据库，更新面板程序、L2TP 脚本与配套源码。x-ui 重启时 Xray 连接可能短暂中断，请在低峰期操作。若有本地代码修改，请先检查差异。全新安装可解压完整包后运行 bash vpn-ui/install.sh。

新建的 L2TP 会话通过 pppd 的 novj 关闭双向 VJ TCP/IP 头部压缩，避免依赖前序压缩状态。原先未协商 VJ 的客户端不会因此改变。认证与 IPsec 配置保持不变。

## 先测基线

    tool=/usr/local/x-ui/vpn/l2tp-performance.sh
    bash "$tool" status
    bash "$tool" diagnose 30

采样开始后立即在手机上测速，上传和下载建议分别采集。PPP rx 表示客户端上传，tx 表示下载，按窗口时间计算平均速率。计数来自本机，系统 UDP、分片、softnet 与 CPU 指标可能包含其他业务。只有相同套接字或接口持续存在时才可比较；未读到相应数据不能当作零丢包。内核插件进程数和启动日志可用于判断实际模式，单独存在 /dev/ppp 不足以证明内核转发。

- 如确认 xl2tpd 在用户态工作，检查发行版内核是否提供 l2tp_ppp 和 ppp 软件包中的 pppol2tp.so。安装时、开机及应用设置时尝试加载内核模块。仅在没有 PPP 会话的维护窗口运行 bash "$tool" activate-kernel 让现有 xl2tpd 重新探测。重连后再检查插件。不能借此给不支持内核模式的二进制增加支持。
- 若重组、分片异常随测速上升，先试 1320 或 1280，再对比 1360。路径允许时才试 1400。MSS 只影响新建 TCP 连接。内层 UDP 或 QUIC 仍需检验 MTU。
- 若 xl2tpd 套接字丢包和 UdpRcvbufErrors 同步增长，可手动运行 bash "$tool" tune-buffer 并立即复测。仅对当前 systemd xl2tpd 进程、配置端口且已有累计丢包的 UDP 套接字尝试提高 SO_RCVBUF。最大请求为 512 KiB，受主机 rmem_max 限制，Linux 返回的数值通常为请求的两倍。不会降低现有缓冲区。该实验依赖 Linux pidfd_getfd 权限，失败时保留权限限制。关闭对应套接字即失效，若需重置监听套接字请在空闲时重启 xl2tpd。不会自动修改全局缓冲区或网卡参数。旧版已写入的系统值会保留至重启或管理员恢复。
- 如果仅单核、softirq 或 steal 很高，应结合 CPU 分配和虚拟化宿主负载定位。若没有本机异常，需对比另一条接入线路和同一设备的 UDP 链路质量。避免根据全机重传计数直接判断隧道丢包。

## 调整与回滚

    bash "$tool" set-mtu 1320
    bash "$tool" diagnose 30
    bash "$tool" rollback

每次设置和回滚后先重连手机。只有当前模式的覆盖值会随 set-mtu 改变。允许 1200 至 1400。原配置 /etc/x-ui/vpn-ui-l2tp-performance.env 中 L2TP_MTU、L2TP_MRU 默认均为 1360，已有配置沿用。L2TP_PLAIN_MTU 或 L2TP_IPSEC_MTU 存在时分别覆盖对应模式的 MTU 和 MRU。L2TP_MSS_CLAMP 接受 true/false、1/0、yes/no、on/off。手工编辑前运行 backup，之后运行 apply。配置应用仅更新新会话的 PPP 参数和专用 MSS 链。若内核缺少 TCPMSS，完整防火墙启动时保留 NAT，单独调整则报错。

rollback 恢复最近一次性能配置备份，不回滚程序或临时套接字。可使用升级时打印的 /root/vpn-ui-backups/l2tp-upgrade-XXXXXXXX/restore.sh 恢复程序与原始性能配置。恢复会重启面板和防火墙服务，不覆盖当前数据库。请妥善保管包含数据库副本的备份目录。
