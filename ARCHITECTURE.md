# wpm 架构文档

## 概览

wpm（Windows Process Manager）采用 **CLI + Daemon 双进程架构**。用户通过 `wpm.exe` 发送命令，`wpmd.exe` 在后台负责实际的进程管理。两者之间通过本地 HTTP API 通信。

```
用户终端
  │
  │  命令行输入
  ▼
wpm.exe (CLI)
  │
  │  HTTP JSON  127.0.0.1:17631
  ▼
wpmd.exe (Daemon)
  │
  ├── 启动子进程 (CREATE_NO_WINDOW)
  ├── 采集 stdout/stderr → log 文件
  └── 状态持久化 → processes.json
```

---

## 目录结构

```
wpm/
├── cmd/
│   ├── wpm/
│   │   └── main.go          # CLI 可执行文件入口
│   └── wpmd/
│       └── main.go          # Daemon 可执行文件入口
│
├── internal/
│   ├── config/
│   │   └── config.go        # 全局常量：端口、数据目录路径
│   ├── model/
│   │   └── process.go       # 共享数据结构
│   ├── store/
│   │   └── store.go         # processes.json 读写
│   ├── process/
│   │   └── manager.go       # 进程生命周期管理
│   ├── api/
│   │   ├── server.go        # HTTP 路由注册
│   │   └── handler.go       # HTTP 处理函数 + 日志工具
│   └── cli/
│       ├── root.go          # Cobra 根命令 + HTTP 工具函数
│       ├── daemon.go        # daemon start / status 子命令
│       └── process.go       # start / ls / attach / logs / stop / restart / remove
│
├── go.mod
├── ARCHITECTURE.md          # 本文档
└── README.md                # 使用文档
```

---

## 模块详解

### config

```
internal/config/config.go
```

集中定义所有路径和网络常量，其他模块均从此处读取，不硬编码。

| 常量 / 函数       | 值                                    |
|----------------|---------------------------------------|
| `DaemonAddr`   | `127.0.0.1:17631`                     |
| `AppDataDir()` | `%LOCALAPPDATA%\wpm`                  |
| `LogsDir()`    | `%LOCALAPPDATA%\wpm\logs`             |
| `ProcessesFile()` | `%LOCALAPPDATA%\wpm\processes.json` |

---

### model

```
internal/model/process.go
```

CLI 和 Daemon 共享的数据结构，通过 JSON 在 HTTP 边界上序列化。

```
ProcessStatus  ("running" | "stopped" | "error")

StartRequest   name, command, args, cwd, env
ProcessInfo    name, command, args, cwd, env,
               status, pid, start_time, stop_time, exit_code, log_file
APIResponse    success, message, data
```

---

### store

```
internal/store/store.go
```

纯粹的文件 I/O 层，负责将 `[]*model.ProcessInfo` 序列化为 `processes.json`，以及反序列化加载。

- 带互斥锁，支持并发读写
- 文件不存在时 `Load()` 返回空列表（非错误）
- 写操作原子性依赖 `os.WriteFile`（先写完再替换）

```
Store
  ├── Load() → []*ProcessInfo
  └── Save([]*ProcessInfo)
```

---

### process

```
internal/process/manager.go
```

核心模块，管理所有子进程的完整生命周期。

#### 数据结构

```go
// 内部运行时状态，不对外暴露
type managed struct {
    cmd        *exec.Cmd
    logFile    *os.File
    done       chan struct{}  // 进程退出时 close
    intentStop bool          // 是否为主动 kill（区分 stopped vs error）
}

type Manager struct {
    mu      sync.RWMutex
    procs   map[string]*model.ProcessInfo  // 全量状态（含已停止）
    running map[string]*managed            // 仅运行中的进程
    onChange func([]*model.ProcessInfo)    // 状态变化回调
}
```

#### 进程启动流程

```
Start(req)
  │
  ├─ 1. 检查是否已在 running map 中且 done 未关闭
  ├─ 2. 打开/追加 log 文件
  ├─ 3. resolveCommand() → 处理 .bat/.cmd 和相对路径
  ├─ 4. exec.Command() + SysProcAttr{HideWindow, CREATE_NO_WINDOW}
  ├─ 5. cmd.Start()
  ├─ 6. 写入 procs map（ProcessInfo）
  ├─ 7. 写入 running map（managed）
  └─ 8. go monitor()  →  异步等待退出
```

#### 命令解析（resolveCommand）

解决三类场景，避免常见错误：

| 输入类型 | 处理方式 |
|---------|---------|
| `.bat` / `.cmd` 文件 | 包装为 `cmd.exe /c <绝对路径> [args...]` |
| 含路径分隔符的相对路径 | 解析为绝对路径（绕过 Go 1.19+ 安全限制） |
| PATH 中的命令名 / 绝对路径 | 不变，交给 `exec.LookPath` |

#### 状态机

```
          Start()
  ──────────────────► running
                         │
              进程自然退出 │ exit code == 0  → stopped
              进程崩溃    │ exit code != 0  → error
              Stop()      │ intentStop=true → stopped
                         ▼
                       stopped / error
                         │
              Restart() / Start()
                         │
                         ▼
                       running
```

#### 并发安全

- `procs` 和 `running` 两张 map 均由 `sync.RWMutex` 保护
- `monitor` goroutine 在 `cmd.Wait()` 返回后才加锁更新状态
- `notifyChange` 在锁内构建快照，再起 goroutine 异步调用 `onChange`，避免锁内 I/O

---

### api

```
internal/api/server.go    # 路由表
internal/api/handler.go   # 处理逻辑
```

使用 Go 1.22 标准库 `http.ServeMux` 的方法+路径模式匹配，无第三方路由依赖。

#### 路由表

| 方法   | 路径                                   | 处理函数        |
|--------|--------------------------------------|----------------|
| GET    | `/api/health`                         | Health         |
| POST   | `/api/processes/start`                | StartProcess   |
| GET    | `/api/processes`                      | ListProcesses  |
| POST   | `/api/processes/{name}/stop`          | StopProcess    |
| POST   | `/api/processes/{name}/restart`       | RestartProcess |
| DELETE | `/api/processes/{name}`               | RemoveProcess  |
| GET    | `/api/processes/{name}/logs`          | GetLogs        |
| GET    | `/api/processes/{name}/logs/stream`   | StreamLogs     |

所有响应统一格式：

```json
{ "success": true,  "data": { ... } }
{ "success": false, "message": "错误描述" }
```

#### 日志流（SSE）

`StreamLogs` 实现了 Server-Sent Events 日志实时推送：

```
StreamLogs
  │
  ├─ 1. 设置响应头 Content-Type: text/event-stream
  ├─ 2. tailLines() 读取末尾 N 行，逐行发送 "data: ...\n\n"
  ├─ 3. Seek 到文件末尾，记录 offset
  └─ 4. 每 100ms 轮询：
           read(buf) from offset
           按换行符切分，发送新行
           Flush()
           检测 ctx.Done()（客户端断开）退出
```

`tailLines` 从文件尾部按 4KB 块反向读取，直到收集到 N 行，避免加载大文件。

---

### cli

```
internal/cli/root.go     # 根命令 + HTTP 工具
internal/cli/daemon.go   # daemon 子命令
internal/cli/process.go  # 进程管理子命令
```

基于 [Cobra](https://github.com/spf13/cobra) 构建命令树。

#### 命令树

```
wpm
├── daemon
│   ├── start     → 查找 wpmd.exe → 隐藏窗口启动 → 轮询就绪
│   └── status    → GET /api/health
├── start         → POST /api/processes/start
├── ls            → GET /api/processes（tabwriter 表格输出）
├── attach        → GET /api/processes/{name}/logs/stream（SSE 消费）
├── logs          → GET /api/processes/{name}/logs 或 /stream
├── stop          → POST /api/processes/{name}/stop
├── restart       → POST /api/processes/{name}/restart
└── remove        → DELETE /api/processes/{name}
```

#### daemon start 流程

```
wpm daemon start
  │
  ├─ 1. GET /api/health → 已运行则提示退出
  ├─ 2. 在 wpm.exe 同目录查找 wpmd.exe
  ├─ 3. exec.Command(wpmd) + SysProcAttr{HideWindow, CREATE_NO_WINDOW}
  ├─ 4. cmd.Start()（不等待，wpmd 独立运行）
  └─ 5. 每 200ms 轮询 /api/health，最多 4 秒，就绪后打印 PID
```

---

## 数据流

### wpm start 完整链路

```
wpm start myapp -- java -jar app.jar
    │
    │ JSON POST /api/processes/start
    ▼
wpmd Handler.StartProcess()
    │
    ▼
Manager.Start()
    ├── resolveCommand("java", ["-jar","app.jar"], "")
    ├── exec.Command("java", "-jar", "app.jar")
    │     SysProcAttr{HideWindow:true, CreationFlags:0x08000000}
    │     Stdout/Stderr → %LOCALAPPDATA%\wpm\logs\myapp.log
    ├── cmd.Start()
    ├── procs["myapp"] = ProcessInfo{status:running, pid:...}
    └── go monitor("myapp", mp)
            │
            └── cmd.Wait() 阻塞，进程退出后更新 status → onChange → Store.Save()
```

### wpm attach 完整链路

```
wpm attach myapp --tail 100
    │
    │ GET /api/processes/myapp/logs/stream?tail=100
    ▼
wpmd Handler.StreamLogs()
    ├── tailLines(logfile, 100)  →  发送历史行
    ├── Seek(0, SeekEnd)
    └── ticker(100ms):
            Read(buf) → 新内容 → SSE "data: ...\n\n" → Flush
    │
    │  text/event-stream
    ▼
wpm cli.streamLogs()
    └── Scanner 逐行读取，打印 data: 前缀之后的内容
```

---

## 关键设计决策

| 问题 | 决策 | 原因 |
|------|------|------|
| 子进程窗口 | `CREATE_NO_WINDOW (0x08000000)` + `HideWindow: true` | 完全隐藏控制台窗口，缺一不可 |
| 日志实时推送 | SSE + 文件轮询（100ms） | 实现简单，无需 inotify/ReadDirectoryChangesW |
| 进程状态区分 | `intentStop` 标志位 | 区分主动停止（stopped）与意外退出（error） |
| .bat/.cmd 支持 | 自动包装 `cmd.exe /c` | CreateProcess 无法直接执行批处理文件 |
| 相对路径 | 解析为绝对路径 | 绕过 Go 1.19+ 的相对路径执行安全限制 |
| 持久化时机 | 每次状态变更异步写盘 | daemon 崩溃后重启可恢复进程配置 |
| daemon 重启恢复 | 所有进程标记为 stopped | 无 Job Object，daemon 退出后子进程也已终止 |

---

## 文件存储

```
%LOCALAPPDATA%\wpm\
├── wpmd.log              # daemon 自身的运行日志
├── processes.json        # 所有进程的持久化状态
└── logs\
    ├── myapp.log         # myapp 的 stdout + stderr 合并输出
    ├── nacos.log
    └── ...
```

`processes.json` 示例：

```json
[
  {
    "name": "nacos",
    "command": "startup.cmd",
    "args": [],
    "cwd": "C:\\nacos\\bin",
    "status": "running",
    "pid": 12345,
    "start_time": "2024-01-01T10:00:00Z",
    "log_file": "C:\\Users\\...\\AppData\\Local\\wpm\\logs\\nacos.log"
  }
]
```
