# wpm — Windows Process Manager

像 Docker Compose 一样管理本机进程。

wpm 是一个轻量的本地进程管理器，适合在 Windows 上托管 Nacos、Minio、Java jar、Node.js、Python、`.bat` / `.cmd` 脚本等开发服务。它会把程序放到后台静默运行，不弹黑窗口，并提供统一的启动、停止、重启、日志查看和 YAML 编排能力。

它解决的是一个很朴素但很常见的问题：本地开发环境里有一堆服务要启动，但你不想每次手动开很多终端窗口，也不想为了本机已有程序专门上 Docker。

---

## 特性

- Windows-first：后台启动控制台程序，不弹黑窗口
- 通用进程托管：Java、Node.js、Python、Go、Minio、Nacos、bat/cmd 脚本都能管
- 统一日志：stdout 和 stderr 写入文件，可实时 `attach` / `logs -f`
- 进程状态：查看 running / stopped / error，异常退出可追日志
- 进程树停止：Windows 下停止进程时会同时终止子进程
- Compose 编排：用 YAML 管理一组本地服务，支持 `up -d`、`down`、`ps`、`logs`
- 轻量 daemon：本地 HTTP API，CLI 和 daemon 分离

---

## 为什么不是这些工具

| 工具 | 适合什么 | wpm 的区别 |
|------|----------|------------|
| Docker Compose | 容器化服务编排 | wpm 管的是本机已有程序和脚本，不要求容器化 |
| pm2 | Node.js 进程管理 | wpm 面向通用本机进程，尤其是 Windows bat/java 服务 |
| nssm / Windows Service Wrapper | 安装成 Windows 服务 | wpm 更适合开发环境频繁 up/down/logs |
| supervisord / systemd | Linux 服务管理 | wpm 的核心体验优先照顾 Windows |
| 批处理脚本 | 简单顺序启动 | wpm 有状态、日志、重启、停止和 compose 编排 |

一句话：**wpm 是给本地开发服务用的轻量进程编排器**。

---

## 安装

### 从源码编译

需要 Go 1.22+。

```bat
git clone <repo>
cd wpm

:: Windows
go build -o wpm.exe  ./cmd/wpm
go build -o wpmd.exe ./cmd/wpmd
go build -o wpm-gui.exe ./cmd/wpm-gui

:: Linux / macOS
go build -o wpm  ./cmd/wpm
go build -o wpmd ./cmd/wpmd
go build -o wpm-gui ./cmd/wpm-gui
```

将 `wpm`（或 `wpm.exe`）、`wpmd`（或 `wpmd.exe`）和 `wpm-gui`（或 `wpm-gui.exe`）放在同一目录下，并将该目录加入系统 `PATH`。

---

## 快速开始

### 使用 GUI

```bat
:: 启动本地 GUI。若 daemon 未运行，GUI 会自动尝试拉起同目录下的 wpmd.exe。
wpm-gui.exe

:: 只启动 GUI 服务，不自动打开浏览器
wpm-gui.exe --no-open
```

`wpmd` 也会直接内置同一套 GUI。daemon 启动后，可以访问 `http://127.0.0.1:17631`。

独立 GUI 默认地址是 `http://127.0.0.1:17632`，适合希望自动拉起 daemon 或单独调试界面时使用。

### 管理单个进程

```bat
:: 1. 启动后台 daemon（只需运行一次）
wpm daemon start

:: 2. 托管一个程序，启动后立即查看输出
wpm start nacos -a --cwd "C:\nacos\bin" -- startup.cmd

:: 3. 查看正在运行的进程
wpm ls

:: 4. 查看所有进程（含已停止）
wpm ls -a

:: 5. 实时查看某个进程的输出
wpm attach nacos

:: 6. 停止
wpm stop nacos

:: 7. 清理所有已停止的进程记录
wpm prune

:: 8. 停止 daemon，并关闭它托管的所有进程
wpm daemon stop
```

### 编排多个服务

把多个进程写进一个 `wpm-compose.yml`，再像 Docker Compose 一样一起启动、查看、停止。

```yaml
name: my-stack

services:
  api:
    command: node
    args:
      - server.js
    working_dir: ./api
    environment:
      NODE_ENV: production
      PORT: "3000"

  worker:
    command: python
    args:
      - worker.py
    working_dir: ./worker
    environment:
      - QUEUE=default
      - LOG_LEVEL=info
```

```bat
:: 前台启动并合并查看日志
wpm compose -f wpm-compose.yml up

:: 后台启动
wpm compose -f wpm-compose.yml up -d

:: 查看这一组服务状态
wpm compose -f wpm-compose.yml ps

:: 停止并移除这一组服务的进程记录
wpm compose -f wpm-compose.yml down
```

### Windows 本地中间件示例

例如你原来用下面这种方式手动启动 Minio 和 Nacos：

```bat
start "Minio" "C:\Minio\minio.bat"

cd "C:\Program Files\nacos\nacos-server-2.2.0.1\nacos\bin"
start "wpm.exe" "start" "nacos-2.2" "startup.cmd"
```

可以改成 `minio-nacos.yml`：

```yaml
name: local

services:
  minio:
    command: minio.bat
    working_dir: "C:\\Minio"

  nacos-2.2:
    command: startup.cmd
    working_dir: "C:\\Program Files\\nacos\\nacos-server-2.2.0.1\\nacos\\bin"
```

然后：

```bat
wpm daemon start
wpm compose -f minio-nacos.yml up -d
wpm compose -f minio-nacos.yml ps
wpm compose -f minio-nacos.yml logs --follow
wpm compose -f minio-nacos.yml down
```

---

## 命令参考

### compose

从 YAML 文件编排一组进程。默认文件名为 `wpm-compose.yml`，体验尽量贴近 Docker Compose，但不包含 build、image、volume、network 等容器概念。

```
wpm compose [-f <file>] <command> [service...]
```

| 命令 | 说明 |
|------|------|
| `up [-d] [service...]` | 启动服务；不加 `-d` 时前台合并日志，Ctrl+C 只退出日志查看 |
| `down [service...]` | 停止并删除服务对应的 wpm 进程记录 |
| `ps` | 查看 compose 文件内服务的状态 |
| `logs [--follow] [--tail N] [service...]` | 查看服务日志；多个服务会自动按服务名前缀合并输出 |
| `restart [-a] [service...]` | 重启服务；`-a` 表示重启后附加日志 |

#### `wpm compose up`

启动 compose 文件里的服务。

```bat
:: 使用默认 wpm-compose.yml，前台启动并合并日志
wpm compose up

:: 指定文件，后台启动
wpm compose -f dev.yml up -d

:: 只启动部分服务
wpm compose -f dev.yml up api worker
```

不加 `-d` 时，`up` 会启动服务并进入合并日志模式。按 Ctrl+C 只会退出日志查看，服务继续在后台运行。

#### `wpm compose down`

停止并移除 compose 文件中对应的 wpm 进程记录。

```bat
:: 停止整组服务
wpm compose -f dev.yml down

:: 只停止某个服务
wpm compose -f dev.yml down api
```

`down` 会按服务名逆序停止，类似“后启动的先停止”。它只删除 wpm 的进程记录，不删除日志文件，也不删除你的程序文件。

#### `wpm compose ps`

查看 compose 文件内服务的状态。

```bat
wpm compose -f dev.yml ps
```

输出示例：

```text
SERVICE    PROCESS          STATUS   PID    UPTIME
-------    -------          ------   ---    ------
minio      local-minio      running  25424  2h3m
nacos-2.2  local-nacos-2.2  running  9648   2h1m
```

#### `wpm compose logs`

查看一组服务的日志。

```bat
:: 查看所有服务最近 100 行
wpm compose -f dev.yml logs

:: 跟随所有服务日志
wpm compose -f dev.yml logs --follow

:: 查看某个服务最近 200 行
wpm compose -f dev.yml logs --tail 200 api
```

多个服务的日志会按服务名前缀合并输出：

```text
api    | server listening on 3000
worker | job started
```

#### `wpm compose restart`

重启 compose 文件中的服务。

```bat
:: 重启全部服务
wpm compose -f dev.yml restart

:: 重启后附加日志
wpm compose -f dev.yml restart -a

:: 只重启 api
wpm compose -f dev.yml restart api
```

**选项：**

| 选项 | 简写 | 默认值 | 说明 |
|------|------|--------|------|
| `--file <文件>` | `-f` | `wpm-compose.yml` | 指定 compose 文件 |
| `up --detach` | `up -d` | false | 后台启动，不附加日志 |
| `logs --tail N` | | 100 | 显示最近 N 行日志 |
| `logs --follow` | | false | 持续跟随日志 |

> `wpm compose -f` 与 `wpm logs -f` 都是常见用法。为了避免冲突，compose 自己的日志跟随使用 `--follow` 长参数。

**YAML 格式：**

```yaml
name: my-stack       # 可选；默认使用文件名，不含扩展名
version: "1"         # 可选；当前仅作为说明字段保留

services:
  service-name:
    command: node              # 必填；可执行文件或脚本
    args:                      # 可选；命令参数
      - server.js
    working_dir: ./app         # 可选；相对路径按 compose 文件所在目录解析
    environment:               # 可选；支持 map 或 KEY=VALUE 列表
      NODE_ENV: production
      PORT: "3000"
```

字段说明：

| 字段 | 必填 | 说明 |
|------|------|------|
| `name` | 否 | 项目名；默认使用 compose 文件名，不含扩展名 |
| `version` | 否 | 说明字段，当前不参与逻辑 |
| `services` | 是 | 服务定义 |
| `services.<name>.command` | 是 | 要运行的命令、脚本或可执行文件 |
| `services.<name>.args` | 否 | 命令参数，推荐写成 YAML 数组 |
| `services.<name>.working_dir` | 否 | 工作目录；相对路径按 compose 文件所在目录解析 |
| `services.<name>.environment` | 否 | 环境变量；支持 map 或 `KEY=VALUE` 列表 |

#### 进程命名规则

compose 启动的实际 wpm 进程名是：

```text
<项目名>-<服务名>
```

例如：

```yaml
name: local
services:
  minio:
    command: minio.bat
```

实际进程名是：

```text
local-minio
```

所以：

```bat
:: compose 视角
wpm compose -f minio-nacos.yml logs minio

:: 普通 wpm 视角
wpm logs local-minio
```

同一个 daemon 中，不同 compose 项目建议使用不同的 `name`，否则进程名会冲突。

#### 路径和参数写法

Windows 路径建议用双反斜杠：

```yaml
working_dir: "C:\\Program Files\\nacos\\nacos-server-2.2.0.1\\nacos\\bin"
```

也可以写相对路径，相对路径会以 compose 文件所在目录为基准：

```yaml
services:
  api:
    command: node
    args:
      - server.js
    working_dir: ./api
```

参数建议一个参数一行，避免空格和引号问题：

```yaml
services:
  java-api:
    command: java
    args:
      - -jar
      - app.jar
      - --server.port=8080
```

环境变量支持 map：

```yaml
environment:
  NODE_ENV: production
  PORT: "3000"
```

也支持列表：

```yaml
environment:
  - NODE_ENV=production
  - PORT=3000
```

**示例：**

```bat
:: 使用默认 wpm-compose.yml
wpm compose up -d

:: 指定文件
wpm compose -f dev.yml up -d

:: 只启动某几个服务
wpm compose -f dev.yml up api worker

:: 查看合并日志
wpm compose -f dev.yml logs --follow

:: 停止并移除
wpm compose -f dev.yml down
```

#### 和 Docker Compose 的差异

wpm compose 借用了 Docker Compose 的交互习惯，但目标不是容器编排。

| Docker Compose | wpm compose |
|----------------|-------------|
| 管理容器 | 管理本机进程 |
| `image` / `build` | 不支持 |
| `volumes` / `networks` | 不支持 |
| `environment` | 支持 |
| `working_dir` | 支持 |
| `up -d` / `down` / `ps` / `logs` | 支持 |

---

### daemon

#### `wpm daemon start`

启动后台 daemon，以隐藏窗口运行，不弹黑框。

```bat
wpm daemon start
```

- 如果 daemon 已在运行，直接提示并退出
- `wpmd.exe` 必须与 `wpm.exe` 在同一目录

#### `wpm daemon status`

检查 daemon 是否正在运行。

```bat
wpm daemon status
```

#### `wpm daemon stop`

优雅停止 daemon，并在退出前停止它当前托管的所有运行中进程。

```bat
wpm daemon stop
```

这和直接在任务管理器里结束 `wpmd.exe` 不一样。`wpm daemon stop` 会让 daemon 先调用内部清理逻辑，停止 Minio、Nacos、Java、bat 脚本等子进程，再保存状态并退出。

如果直接强杀 `wpmd.exe`，操作系统不会给它执行清理代码的机会，已经启动的子进程可能继续运行。新的 daemon 再启动时只能从状态文件恢复记录，无法重新拿到旧子进程的管理句柄，这会导致“进程还在，但 wpm 管不到”的情况。

---

### start

启动一个托管进程。

```
wpm start <name> [选项] -- <命令> [参数...]
```

`--` 之后是实际要运行的命令及其参数。`<name>` 是进程的唯一标识，后续所有操作都用这个名字。

**选项：**

| 选项 | 简写 | 默认值 | 说明 |
|------|------|--------|------|
| `--cwd <目录>` | | CLI 当前目录 | 设置进程工作目录 |
| `--env KEY=VALUE` | | | 设置环境变量（可重复多次） |
| `--attach` | `-a` | false | 启动后立即进入日志流 |
| `--tail N` | | 20 | `--attach` 时先显示最近 N 行历史 |

**示例：**

```bat
:: 启动后立即查看输出（最常用）
wpm start nacos -a --cwd "C:\nacos\bin" -- startup.cmd

:: 后台静默启动
wpm start myapp -- java -jar app.jar

:: 指定工作目录
wpm start myapp --cwd "C:\apps\myapp" -- java -jar app.jar

:: 设置环境变量
wpm start myapp --env JAVA_OPTS=-Xmx512m --env PORT=8080 -- java -jar app.jar

:: 启动后显示最近 100 行历史再跟随
wpm start myapp -a --tail 100 -- java -jar app.jar

:: 直接运行 .bat / .cmd 脚本（无需手动加 cmd /c）
wpm start nacos --cwd "C:\nacos\bin" -- startup.cmd

:: 路径含空格时必须加引号
wpm start nacos -- "C:\Program Files\nacos\bin\startup.cmd"

:: 运行 cmd 内置命令
wpm start ping-test -- cmd /c "ping -t 127.0.0.1"

:: Node.js 服务
wpm start api --cwd "C:\projects\api" --env NODE_ENV=production -- node server.js

:: Linux shell 脚本（自动用 /bin/sh 执行）
wpm start deploy -- deploy.sh production
```

> **注意：路径含空格必须加引号。**
> `C:\Program Files\...` 在命令行中会被空格截断，需写成 `"C:\Program Files\..."`。
>
> **推荐做法：** 用 `--cwd` 指定含空格的目录，命令只写文件名：
> ```bat
> wpm start nacos --cwd "C:\Program Files\nacos\bin" -- startup.cmd
> ```

> **关于 `--attach`：** Ctrl+C 只退出日志查看，进程本身继续在后台运行。

---

### ls

列出进程。默认只显示运行中的进程，与 `docker ps` 行为一致。

```
wpm ls [-a]
```

| 选项 | 简写 | 说明 |
|------|------|------|
| `--all` | `-a` | 显示全部进程，包括 stopped 和 error |

```bat
:: 只看正在运行的（默认）
wpm ls

:: 看全部，包括已停止的旧进程
wpm ls -a
```

输出示例：

```
NAME       STATUS   PID    UPTIME  COMMAND
----       ------   ---    ------  -------
nacos      running  12345  5m32s   startup.cmd
myapp      running  6789   1h23m   java -jar app.jar
```

```bat
:: wpm ls -a 输出
NAME       STATUS   PID    UPTIME  COMMAND
----       ------   ---    ------  -------
nacos      running  12345  5m32s   startup.cmd
myapp      running  6789   1h23m   java -jar app.jar
old-job    stopped  -      -       node worker.js
crashed    error    -      -       python bad_script.py
```

**STATUS 说明：**

| 状态 | 含义 |
|------|------|
| `running` | 进程正在运行 |
| `stopped` | 进程已停止（正常退出或被 `wpm stop` 停止） |
| `error`   | 进程异常退出（非零退出码） |

---

### attach

实时查看进程的 stdout/stderr 输出流（Ctrl+C 退出，进程继续运行）。

```
wpm attach <name> [--tail N]
```

| 选项 | 默认值 | 说明 |
|------|--------|------|
| `--tail N` | 50 | 先显示最近 N 行历史，再跟随新输出 |

```bat
wpm attach myapp
wpm attach myapp --tail 100
```

---

### logs

查看进程日志。

```
wpm logs <name> [--tail N] [--follow]
```

| 选项 | 简写 | 默认值 | 说明 |
|------|------|--------|------|
| `--tail N` | | 200 | 显示最近 N 行 |
| `--follow` | `-f` | false | 持续跟随新输出（类似 `tail -f`） |

```bat
:: 查看最近 200 行（默认）
wpm logs myapp

:: 查看最近 50 行
wpm logs myapp --tail 50

:: 跟随实时输出
wpm logs myapp -f
```

> `wpm logs -f` 和 `wpm attach` 效果相同，区别仅在于默认 tail 行数（200 vs 50）。

---

### stop

停止一个正在运行的进程（会同时终止其所有子进程）。

```bat
wpm stop <name>
```

停止后状态变为 `stopped`，配置保留，可用 `wpm restart` 重新启动。

---

### restart

重启一个进程（运行中或已停止均可）。

```bat
wpm restart <name>
```

使用原始命令、参数、工作目录、环境变量重新启动。

---

### rm / remove

删除一个或多个已停止的进程记录（`rm` 和 `remove` 等价）。

```
wpm rm <name> [name2 ...]
```

```bat
:: 删除单个
wpm rm old-job

:: 批量删除
wpm rm nacos nacos-2.2 old-job

:: 别名
wpm remove old-job
```

只删除 wpm 的记录，**不删除日志文件**。运行中的进程无法删除，需先 `wpm stop`。

---

### prune

一键清除所有 stopped 和 error 状态的进程记录（运行中的不受影响）。

```
wpm prune [-f]
```

| 选项 | 简写 | 说明 |
|------|------|------|
| `--force` | `-f` | 跳过确认，直接删除 |

```bat
:: 列出待删项并确认
wpm prune

:: 直接删除，不询问（适合脚本）
wpm prune -f
```

---

## 数据文件

### Windows

| 路径 | 内容 |
|------|------|
| `%LOCALAPPDATA%\wpm\processes.json` | 进程配置与状态 |
| `%LOCALAPPDATA%\wpm\logs\<name>.log` | 进程 stdout + stderr |
| `%LOCALAPPDATA%\wpm\wpmd.log` | daemon 自身运行日志 |

### Linux / macOS

| 路径 | 内容 |
|------|------|
| `~/.local/share/wpm/processes.json` | 进程配置与状态 |
| `~/.local/share/wpm/logs/<name>.log` | 进程 stdout + stderr |
| `~/.local/share/wpm/wpmd.log` | daemon 自身运行日志 |

日志文件追加写入，重启进程后日志续写（不清空）。daemon 重启后恢复进程列表，但状态标记为 `stopped`，不会自动重新拉起。

---

## 常见场景

### 托管 Nacos（启动后实时看日志）

```bat
wpm daemon start
wpm start nacos -a --cwd "C:\nacos\bin" -- startup.cmd
```

### 使用 Compose 托管 Nacos + Minio

`minio-nacos.yml`：

```yaml
name: local

services:
  minio:
    command: minio.bat
    working_dir: "C:\\Minio"

  nacos-2.2:
    command: startup.cmd
    working_dir: "C:\\Program Files\\nacos\\nacos-server-2.2.0.1\\nacos\\bin"
```

启动：

```bat
wpm daemon start
wpm compose -f minio-nacos.yml up -d
wpm compose -f minio-nacos.yml ps
```

如果 `wpm ls` 看不到服务，先用 `wpm ls -a` 或 `wpm compose ps` 看状态。`wpm ls` 默认只显示 running；如果服务因为端口占用退出，会显示为 error，需要看日志排查：

```bat
wpm compose -f minio-nacos.yml logs minio
wpm compose -f minio-nacos.yml logs nacos-2.2
```

### 托管 Java 服务

```bat
wpm start myservice ^
  --cwd "C:\apps\myservice" ^
  --env JAVA_OPTS=-Xmx1g ^
  --env SPRING_PROFILES_ACTIVE=prod ^
  -a -- java -jar myservice.jar
```

### 托管 Node.js

```bat
wpm start api ^
  --cwd "C:\projects\api" ^
  --env NODE_ENV=production ^
  --env PORT=3000 ^
  -- node server.js
```

### 查看是否有服务挂掉

```bat
wpm ls -a
:: STATUS 为 error 说明异常退出
wpm logs myservice --tail 100
```

### 批量重启所有服务

```bat
wpm restart nacos
wpm restart myservice
wpm restart api
```

### 清理所有旧记录

```bat
:: 交互确认
wpm prune

:: 直接清理
wpm prune -f
```

### 排查端口占用

如果服务启动后立刻变成 `error`，常见原因是端口已被别的进程占用。

```bat
:: 查端口占用
netstat -ano | findstr 9000
netstat -ano | findstr 8848

:: 根据 PID 查进程
tasklist | findstr <pid>

:: 确认无误后结束旧进程
taskkill /F /PID <pid>
```

---

## 常见问题

**Q：路径带空格报错 `executable file not found`**

```bat
:: 错误
wpm start app -- C:\Program Files\app\start.bat

:: 正确：加引号
wpm start app -- "C:\Program Files\app\start.bat"

:: 更推荐：用 --cwd 绕开空格
wpm start app --cwd "C:\Program Files\app" -- start.bat
```

**Q：stop 后新进程仍然报端口冲突**

旧进程的子进程（如 java.exe）可能还在运行。wpm stop 会用 `taskkill /F /T` 杀掉整棵进程树，若仍有残留可手动确认：

```bat
tasklist | findstr java
netstat -ano | findstr 8848
taskkill /F /PID <pid>
```

**Q：daemon 启动失败**

```bat
:: 检查 daemon 日志
type %LOCALAPPDATA%\wpm\wpmd.log
```

确认 `wpmd.exe` 与 `wpm.exe` 在同一目录。

**Q：attach / logs 没有输出**

进程可能还未产生任何输出，或已经退出：

```bat
wpm ls -a
wpm logs myapp --tail 50
```

**Q：`wpm compose up -d` 后 `wpm ls` 看不到服务**

`wpm ls` 默认只显示 running。先看全部状态：

```bat
wpm ls -a
wpm compose -f wpm-compose.yml ps
```

如果服务是 `error`，说明程序启动后异常退出，通常是命令路径错误、工作目录错误、端口占用或程序自身配置错误。继续看日志：

```bat
wpm compose -f wpm-compose.yml logs <service>
```

**Q：compose 服务名和 wpm 进程名为什么不一样**

compose 会加项目前缀。比如：

```yaml
name: local
services:
  minio:
    command: minio.bat
```

服务名是 `minio`，实际 wpm 进程名是 `local-minio`。

```bat
:: compose 子命令里用服务名
wpm compose -f minio-nacos.yml logs minio

:: 普通 wpm 命令里用完整进程名
wpm logs local-minio
```

**Q：重启 daemon 后进程没有自动恢复运行**

daemon 退出时子进程也会终止，重启后需手动执行：

```bat
wpm restart nacos
wpm restart myservice
```

**Q：为什么强制关闭 `wpmd.exe` 后，Minio / Nacos 还在运行，重新启动 daemon 后管理丢失**

因为强制结束 daemon 时，它没有机会执行退出清理逻辑。Minio、Nacos 这类程序是 daemon 启动出来的子进程，但 daemon 被强杀后，子进程可能继续留在系统里运行。新的 daemon 进程不是这些旧进程的父进程，也没有旧的进程句柄，所以无法继续管理它们。

正确做法是：

```bat
wpm daemon stop
```

它会让 daemon 先停止所有托管进程，再退出。只有在 daemon 卡死且无法响应时，才建议手动结束 `wpmd.exe`，然后自行用 `taskkill` 清理残留进程。

**Q：.bat 脚本启动后立即停止**

查看日志确认报错原因：

```bat
wpm logs myapp -f
```

---

## HTTP API

daemon 在 `127.0.0.1:17631` 提供 HTTP API。

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/health` | 健康检查 |
| POST | `/api/shutdown` | 优雅停止 daemon 和托管进程 |
| GET | `/api/processes` | 列出所有进程 |
| POST | `/api/processes/start` | 启动进程 |
| POST | `/api/processes/{name}/stop` | 停止进程 |
| POST | `/api/processes/{name}/restart` | 重启进程 |
| DELETE | `/api/processes/{name}` | 删除进程记录 |
| GET | `/api/processes/{name}/logs?tail=N` | 获取日志 |
| GET | `/api/processes/{name}/logs/stream?tail=N` | 实时日志流（SSE） |

```bat
:: 健康检查
curl http://127.0.0.1:17631/api/health

:: 查看所有进程
curl http://127.0.0.1:17631/api/processes

:: 启动进程
curl -X POST http://127.0.0.1:17631/api/processes/start ^
  -H "Content-Type: application/json" ^
  -d "{\"name\":\"myapp\",\"command\":\"java\",\"args\":[\"-jar\",\"app.jar\"],\"cwd\":\"C:\\apps\"}"

:: 停止 / 重启 / 删除
curl -X POST   http://127.0.0.1:17631/api/processes/myapp/stop
curl -X POST   http://127.0.0.1:17631/api/processes/myapp/restart
curl -X DELETE http://127.0.0.1:17631/api/processes/myapp

:: 查看日志
curl "http://127.0.0.1:17631/api/processes/myapp/logs?tail=100"

:: 实时日志流（SSE）
curl -N "http://127.0.0.1:17631/api/processes/myapp/logs/stream?tail=50"
```

---

## 已知限制

- 不支持交互式 stdin（attach 只能看输出，不能输入）
- 不支持作为系统服务运行（daemon 需手动启动）
- daemon 重启后进程不会自动恢复运行
- compose 当前不支持 `build`、`image`、`depends_on`、`restart`、`healthcheck`、`volumes`、`networks`
- 日志文件只追加，不自动轮转（需手动清理 `logs\` 目录）

---

## 路线图

- `depends_on`：按依赖顺序启动服务
- `restart: always / on-failure`：异常退出自动拉起
- `healthcheck`：通过端口或 HTTP 判断服务是否真的可用
- `wpm compose config`：显示解析后的 compose 配置
- `wpm compose ls`：列出已托管的 compose 项目
- 日志轮转和日志清理策略
