# local-manager (planb)

A lightweight terminal tool to check which ports are in use, see what process is holding them, and manage local background servers with custom names, split logs, and an optional on-demand local AI.

---

## Features
- Shows active ports, what they are used for, and which process owns them.
- Give your hosted scripts/servers short, easy-to-remember names (IDs).
- Splits stdout and stderr into separate timestamped log files (`_logs.log` and `_err.log`).
- Supports startup delays, system auto-start toggles, and SQLite-backed config storage.
- Fast rule-based natural-language commands with zero idle RAM overhead.
- Optional bundled local AI (`llama-server` + small `.gguf` model) that runs on-demand when turned on.

---

## Build & Run

First, `cd` into the `planb` project folder (check with `pwd`).

### Windows
Build:
```powershell
go build -buildvcs=false -o planb.exe .\cmd\planb

Run:

.\planb.exe open
macOS (Apple Silicon / M-Series)

Cross-compile from Windows:

$env:GOOS="darwin"; $env:GOARCH="arm64"; go build -buildvcs=false -o planb-mac .\cmd\planb

Run on Mac:

chmod +x ~/planb-mac
~/planb-mac open
Linux (amd64)

Cross-compile from Windows:

$env:GOOS="linux"; $env:GOARCH="amd64"; go build -buildvcs=false -o planb-linux .\cmd\planb

Run on Linux:

chmod +x ~/planb-linux
~/planb-linux open
Important: Reset Environment (Windows)

If you cross-compiled for Mac or Linux from Windows, clear the env variables before building for Windows again:

Remove-Item Env:GOOS, Env:GOARCH
Basic Commands

Inside the planb terminal:

add PY01 testweb py E:\temp-server\test-server.py
start PY01
stop PY01
delete PY01
Natural-Language Quick Commands

These work directly via the built-in fast parser (no AI server required):

refresh PY01 process
make the PY01 process delay by 10 sec
make the PY01 process delay back to zero
turn on autostart for PY01
turn off autostart for PY01
add this process located E:\temp-server name it as web02 cmd py E:\temp-server\test-server.py
Optional Local AI Setup

For free-form commands and error triage, planb can launch a bundled CPU-only llama-server on demand (127.0.0.1:11434). When turned off, it uses no background RAM.

Create the AI folder:
Windows: C:\Users\<YourUser>\.planb\ai\
macOS / Linux: ~/.planb/ai/
Place both files inside that folder:
llama-server.exe (or llama-server on macOS/Linux) — CPU build from llama.cpp
model.gguf — a small quantized instruct model (~300–500 MB, such as Qwen3-0.6B-Q4_K_M.gguf or Gemma-3-270M-it-Q4_K_M.gguf, renamed to model.gguf)
Toggle it inside planb:
ai on
ai off

###

Sample Python Server (test-server.py)

Save this as E:\temp-server\test-server.py (or any folder you like) to test adding, starting, logging, and stopping a process:

from http.server import HTTPServer, BaseHTTPRequestHandler

PORT = 8080

class SimpleHandler(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-type", "text/plain")
        self.end_headers()
        msg = f"test-server is running on port {PORT}\n"
        self.wfile.write(msg.encode())

if __name__ == "__main__":
    print(f"Starting test server on [http://127.0.0.1](http://127.0.0.1):{PORT}", flush=True)
    server = HTTPServer(("127.0.0.1", PORT), SimpleHandler)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("Shutting down test server...", flush=True)
        server.server_close()

Run it through planb:

add PY01 testweb py E:\temp-server\test-server.py
start PY01