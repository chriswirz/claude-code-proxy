# Project Structure

## Files Overview

### Core Application

| File | Purpose |
|------|---------|
| `main.go` | Main proxy application - HTTP server, reverse proxy logic, config loading |
| `go.mod` | Go module definition |
| `claude-proxy.exe` | Compiled Windows binary (already built) |
| `claude-proxy` | Compiled Linux/macOS binary (after building) |

### Configuration

| File | Purpose |
|------|---------|
| `config.json` | Main configuration file (used by proxy at runtime) |
| `config.example.dev.json` | Example development configuration (debug logging, local llama) |
| `config.example.prod.json` | Example production configuration (standard logging, remote llama) |

### Documentation

| File | Purpose |
|------|---------|
| `README.md` | Complete documentation - features, config options, usage, troubleshooting |
| `QUICKSTART.md` | 5-minute quick start guide - fastest way to get running |
| `DEPLOYMENT.md` | Detailed deployment guide - systemd, Kubernetes, Docker, production setup |
| `PROJECT_STRUCTURE.md` | This file - overview of all files |

### Build & Setup

| File | Purpose |
|------|---------|
| `setup.sh` | Linux/macOS setup script - builds binary, creates config |
| `setup.bat` | Windows setup script - builds binary, creates config |
| `test.sh` | Test script - validates proxy is working correctly |
| `Dockerfile` | Docker image definition - multi-stage build, alpine base |
| `docker-compose.yml` | Docker Compose - runs proxy + llama.cpp together |

### Deployment

| File | Purpose |
|------|---------|
| `claude-proxy.service` | systemd service file - auto-start on Linux |

### Git

| File | Purpose |
|------|---------|
| `.gitignore` | Excludes binaries, logs, IDE files from git |

## Quick Navigation

**Want to...**

- **Get started quickly?** → Read `QUICKSTART.md`
- **Understand all options?** → Read `README.md`
- **Deploy to production?** → Read `DEPLOYMENT.md`
- **Run on Linux?** → Use `setup.sh` or see `DEPLOYMENT.md`
- **Run on Windows?** → Use `setup.bat`
- **Run in Docker?** → Use `docker-compose up`
- **Test if it works?** → Run `test.sh`
- **Configure for dev?** → Copy `config.example.dev.json` to `config.json`
- **Configure for prod?** → Copy `config.example.prod.json` to `config.json`

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                     Claude Code                              │
└──────────────────────────┬──────────────────────────────────┘
                           │ HTTP/JSON
                           ▼
┌─────────────────────────────────────────────────────────────┐
│              Claude Code Proxy (main.go)                    │
│  - Routes requests to llama.cpp                             │
│  - Transforms endpoints if needed                           │
│  - Handles logging and monitoring                           │
│  - Manages timeouts and connections                         │
└──────────────────────────┬──────────────────────────────────┘
                           │ HTTP/JSON
                           ▼
┌─────────────────────────────────────────────────────────────┐
│              llama.cpp (http://10.10.0.200:11434)           │
│  - Provides LLM inference                                   │
│  - OpenAI-compatible API                                    │
└─────────────────────────────────────────────────────────────┘
```

## Configuration Flow

```
config.json (or config.example.*.json)
     │
     ▼
main.go: loadConfig()
     │
     ├─ Proxy settings (addr, port, timeouts)
     ├─ Logging settings (level, format)
     ├─ Transform settings (auth, headers)
     └─ Route mappings (Claude API → llama.cpp)
     │
     ▼
HTTP Server starts
     │
     ├─ Listen on configured address:port
     ├─ Set up reverse proxy to upstream
     └─ Register request handlers
     │
     ▼
Ready to serve requests
```

## Build Output

After building:
- **Windows**: `claude-proxy.exe` (can be run directly or renamed/moved)
- **Linux/macOS**: `claude-proxy` (executable binary)

All platform binaries are self-contained with no external dependencies needed at runtime.

## Data Flow for a Request

```
1. Client sends request to http://localhost:8080/v1/messages
                              │
                              ▼
2. Proxy receives request at handler
                              │
                              ├─ Log request
                              ├─ Map route: /v1/messages → /v1/chat/completions
                              ├─ Validate auth (if configured)
                              └─ Forward to upstream
                              │
                              ▼
3. llama.cpp processes request at http://upstream/v1/chat/completions
                              │
                              ▼
4. llama.cpp sends response back
                              │
                              ▼
5. Proxy receives response
                              │
                              ├─ Log response
                              └─ Forward to client
                              │
                              ▼
6. Client receives response from http://localhost:8080
```

## File Dependencies

```
claude-proxy.exe
  ├─ main.go (source)
  ├─ config.json (runtime)
  └─ Go stdlib (built-in)

setup.sh/setup.bat
  └─ main.go (to build)
     └─ go.mod

docker-compose.yml
  ├─ Dockerfile (to build image)
  ├─ main.go (source)
  └─ config.json (mount in container)

test.sh
  └─ Running proxy (localhost:8080)

claude-proxy.service
  └─ claude-proxy binary (systemd)
```

## Typical Workflow

### Development
1. Edit `main.go`
2. Run `go build -o claude-proxy .`
3. Run `./claude-proxy`
4. Test with `curl http://localhost:8080/health`

### Testing
1. Run `setup.sh` (or `setup.bat`)
2. Run `./claude-proxy`
3. In another terminal, run `./test.sh`

### Deployment
1. Choose environment config: `cp config.example.prod.json config.json`
2. Edit `config.json` with production values
3. Run `setup.sh` to build
4. Option A (systemd): `sudo cp claude-proxy.service /etc/systemd/system/`
5. Option B (Docker): `docker build -t claude-proxy .` then `docker run ...`
6. Verify: `curl http://localhost:8080/health`

## Notes

- All Go standard library only (no external dependencies)
- Binary is statically compiled, can run anywhere
- Config is JSON and validated at startup
- Logs include request/response info automatically
- Health check endpoint at `/health` for monitoring
- Graceful shutdown on SIGINT/SIGTERM
