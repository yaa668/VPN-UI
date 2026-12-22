# 轻量化与自启动实施记录

基线为 main 的 93a8d3545ddc56ab5f4d33334acb1b6680af16d2。开发分支为 performance/lightweight-autostart-20261222。已确认在通过验证后合并 main。

- [x] 核对上传包、主分支和现有任务依赖，配置分支测试。
- [x] 移除在线账号和设备统计，保留 TCP、UDP 计数和入站累计流量。
- [x] 优化采样、流量入账、任务互斥、直接转发与故障恢复。
- [x] 安装和升级时默认开机自启动，补齐服务检查、备份和回滚。
- [x] 分支[构建和测试](https://github.com/yaa668/VPN-UI/actions/runs/51002425337)及[双架构试打包](https://github.com/yaa668/VPN-UI/actions/runs/51002425415)通过。

## 中断恢复

使用 GitHub 分支最新提交和本文的勾选状态继续工作。先查看对应提交的 Actions 日志，再进行下一项。每次提交检查分支头，禁止覆盖并行更新。若 main 已经包含最新分支提交，则仅复核正式构建和发布包的 SHA256，避免重复合并。服务器部署及 24/72 小时实机测速单独记录，不能用构建结果代替。

## 分支验证记录

- [95d57f7 的构建与 Debian 12 后端测试](https://github.com/yaa668/VPN-UI/actions/runs/51001442754) 已通过。
- 部署时等待网络就绪，面板和转发服务遇到故障限次重试。安装器将校验面板 PID、Xray 子进程和按配置启用的协议服务。开发分支只演练打包，正式包由 main 发布。

## 部署与回滚

在 Debian 或 Ubuntu 的 root 终端运行升级命令，安排短暂断线窗口。若当前版本已使用 Libreswan，升级会保留已有的完整 Xray 和 Geo 数据，以及面板配置、账号和入站。若是早期 strongSwan 版本，原安装器的 IPsec 迁移会先备份旧配置，包管理器的变更不在程序回滚范围内。

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/yaa668/VPN-UI/main/quick-install.sh) --upgrade
```

旧版程序存在时，安装器会输出本次专用的 `bash /root/vpn-ui-backups/lite-XXXXXXXX/restore.sh` 命令。请使用实际输出的目录。服务验证失败会尝试自动恢复程序与启动文件，手动回滚也保留当前数据库。停服后的数据库与密钥副本存放在同目录的 data 下，含敏感信息。请保留足够空间并限制访问。升级时遭遇断电或强制终止，可从该目录执行恢复，再次运行升级命令。

## 验收与实机复测

- [分支单元测试、竞态检测、Debian 12 后端测试](https://github.com/yaa668/VPN-UI/actions/runs/51002205676) 通过。程序回滚、已有数据保护、未启用协议、缺失子进程和失效 PID 已在隔离脚本中验证。
- 首页可见时约每 5 秒刷新系统指标，TCP/UDP 每 10 秒按需合并 IPv4 和 IPv6 套接字条目。UDP 数值是套接字数量。默认出口网卡只计算一次。无管理员访问时，停止扫描套接字表。不开启账号、设备或 PPP 会话统计，旧数据库无需删表。
- 普通入站约每 30 秒计量，存在配额或过期时间时约每 10 秒计量和检查。Xray 使用现有直连出口，保留私网等阻断和自定义路由。L2TP 和 IKEv2 使用内核转发和原有 NAT。
- 部署后分别在空载、持续负载、出现卡顿及运行 24/72 小时时手动运行 `bash /usr/local/x-ui/vpn/network-status.sh`。在相同负载下每次间隔 60 秒采两份，比较连接跟踪占用、队列积压、软中断丢包、重传及进程内存变化。该命令不安装常驻监控。使用同一测速端点对比直连、SS、L2TP 和 IKEv2 的上下行与延迟。重启后再次核对开启与关闭的协议状态，确认流量没有重复入账。

## 最终检查点

在 [Actions](https://github.com/yaa668/VPN-UI/actions) 按提交号查看构建、竞态检查和真实面板启动测试。只有 main 或版本标签发布正式包。若 main 已合并此分支，核对 [latest](https://github.com/yaa668/VPN-UI/releases/tag/latest) 的两个附件、构建日志中的 SHA256 和包内 BUILD_COMMIT 后即可部署。项目分支和历史记录保留，未对生产服务器执行安装或重启。

- [32d1181 应用测试与竞态检查](https://github.com/yaa668/VPN-UI/actions/runs/51003041473)和[容器内面板、Xray、双架构打包验证](https://github.com/yaa668/VPN-UI/actions/runs/51003041356)均通过。在临时目录以模拟服务演练首次安装、升级、启动失败回滚，确认原有数据库及自定义 Geo 数据保留。已修复传齐四个参数后非交互首次安装仍被拒绝的问题，补充完整参数和缺失密码两种回归测试。
