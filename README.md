# Claude Code Proxy for llama.cpp

[![build-and-publish](https://github.com/chriswirz/claude-code-proxy/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/chriswirz/claude-code-proxy/actions/workflows/release.yml?query=branch%3Amain)

A Go-based HTTP proxy that routes Claude Code API traffic to a local llama.cpp instance. Everything is configurable via `config.json`.

![Logo](ccr.png)

## Features

- **Reverse proxy** to forward requests to llama.cpp
- **Route mapping** from Claude API endpoints to llama.cpp endpoints
- **Configurable timeouts** and connection settings
- **JSON/text logging** with request/response tracking
- **Health check endpoint** for monitoring
- **CORS support** for cross-origin requests
- **Graceful shutdown** handling
- **Auth header management** (optional pass-through)

![Example](example.png)

## Prerequisites

- Go 1.21 or later
- A running llama.cpp instance (default: `http://10.10.0.200:11434`)

## Build

```bash
go mod download
go build -o claude-proxy .
```

## Configuration

All settings are configured via `config.json`:

```json
{
  "proxy": {
    "listen_addr": "127.0.0.1",
    "listen_port": 8080,
    "upstream_url": "http://10.10.0.200:11434",
    "request_timeout_seconds": 300,
    "idle_timeout_seconds": 90
  },
  "logging": {
    "level": "info",
    "format": "json"
  },
  "transform": {
    "enabled": true,
    "claude_api_key_required": false,
    "pass_through_auth_headers": false
  },
  "routes": {
    "/v1/messages": "/v1/chat/completions",
    "/v1/models": "/v1/models"
  }
}
```

### Configuration Options

#### Proxy Settings
- `listen_addr` - IP address to bind to (default: `127.0.0.1`)
- `listen_port` - Port to listen on (default: `8080`)
- `upstream_url` - llama.cpp instance URL (default: `http://10.10.0.200:11434`)
- `request_timeout_seconds` - Request timeout in seconds (default: `300`)
- `idle_timeout_seconds` - Idle timeout in seconds (default: `90`)

#### Logging Settings
- `level` - Log level (`debug`, `info`, `warn`, `error`) (default: `info`)
- `format` - Log format (`json` or `text`) (default: `json`)

#### Transform Settings
- `enabled` - Enable request transformation (default: `true`)
- `claude_api_key_required` - Require Authorization header (default: `false`)
- `pass_through_auth_headers` - Pass auth headers to upstream (default: `false`)

#### Routes
Map Claude API routes to llama.cpp routes. By default:
- `/v1/messages` → `/v1/chat/completions`
- `/v1/models` → `/v1/models`

## Usage

### Run the proxy

```bash
./claude-proxy
```

The proxy will:
1. Load configuration from `config.json`
2. Start listening on the configured address and port
3. Forward all requests to the llama.cpp instance

### Health Check

Check if the proxy is running:

```bash
curl http://localhost:8080/health
```

Response:
```json
{
  "status": "ok",
  "upstream": "http://10.10.0.200:11434",
  "timestamp": "2026-06-20T12:34:56Z"
}
```

### Configure Claude Code

To use this proxy with Claude Code, set environment variables to redirect API traffic to the proxy and configure it for local models.

#### Environment Variables

| Variable | Purpose | Example |
|----------|---------|---------|
| `ANTHROPIC_BASE_URL` | (REQUIRED) Redirect API endpoint to the proxy | `http://localhost:11434` |
| `ANTHROPIC_AUTH_TOKEN` | API key for alternate endpoint | `sk-local-model` (any value works) |
| `ANTHROPIC_MODEL` | Overrides the default model choice across your session globally. | `/home/nvidia/.cache/huggingface/hub/models--unsloth--Qwen3-Coder-Next-GGUF/snapshots/ce09c67b53bc8739eef83fe67b2f5d293c270632/Qwen3-Coder-Next-UD-IQ3_XXS.gguf` |
| `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` | Disable telemetry and update checks | 1 |
| `DISABLE_PROMPT_CACHING` | Disable prompt caching (for models that don't support it) | 1 |
| `DISABLE_INTERLEAVED_THINKING` | disable thinking feature | 1 |
| `CLAUDE_CODE_DISABLE_EXTENDED_THINKING ` | alternative thinking disable flag | 1 |

#### Windows

**Command Prompt:**
```cmd
set ANTHROPIC_BASE_URL=http://localhost:11434
set ANTHROPIC_AUTH_TOKEN=sk-local-model
set CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1
set DISABLE_PROMPT_CACHING=1
claude
```

**PowerShell:**
```powershell
$env:ANTHROPIC_BASE_URL = "http://localhost:11434"
$env:ANTHROPIC_AUTH_TOKEN = "sk-local-model"
$env:CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC = 1
$env:DISABLE_PROMPT_CACHING = 1
claude
```

**Or in a batch file (.bat):**
```batch
@echo off
set ANTHROPIC_BASE_URL=http://localhost:11434
set ANTHROPIC_AUTH_TOKEN=sk-local-model
set CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1
set DISABLE_PROMPT_CACHING=1
claude
```

**Or using VS Code `.env` file:**
Create `.env` in your project:
```
ANTHROPIC_BASE_URL=http://localhost:11434
ANTHROPIC_AUTH_TOKEN=sk-local-model
CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1
DISABLE_PROMPT_CACHING=1
```

#### Linux

**Bash/Zsh (temporary for current session):**
```bash
export ANTHROPIC_BASE_URL=http://localhost:11434
export ANTHROPIC_AUTH_TOKEN=sk-local-model
export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1
export DISABLE_PROMPT_CACHING=1
claude-code
```

**Bash/Zsh (permanent - add to ~/.bashrc or ~/.zshrc):**
```bash
echo 'export ANTHROPIC_BASE_URL=http://localhost:11434' >> ~/.bashrc
echo 'export ANTHROPIC_AUTH_TOKEN=sk-local-model' >> ~/.bashrc
echo 'export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1' >> ~/.bashrc
echo 'export DISABLE_PROMPT_CACHING=1' >> ~/.bashrc
source ~/.bashrc
```

**Or as a shell script:**
```bash
#!/bin/bash
export ANTHROPIC_BASE_URL=http://localhost:11434
export ANTHROPIC_AUTH_TOKEN=sk-local-model
export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1
export DISABLE_PROMPT_CACHING=1
claude-code
```

#### macOS

**Bash/Zsh (temporary):**
```bash
export ANTHROPIC_BASE_URL=http://localhost:11434
export ANTHROPIC_AUTH_TOKEN=sk-local-model
export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1
export DISABLE_PROMPT_CACHING=1
claude-code
```

**Zsh (permanent - add to ~/.zshrc):**
```bash
echo 'export ANTHROPIC_BASE_URL=http://localhost:11434' >> ~/.zshrc
echo 'export ANTHROPIC_AUTH_TOKEN=sk-local-model' >> ~/.zshrc
echo 'export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1' >> ~/.zshrc
echo 'export DISABLE_PROMPT_CACHING=1' >> ~/.zshrc
source ~/.zshrc
```

**Bash (permanent - add to ~/.bash_profile):**
```bash
echo 'export ANTHROPIC_BASE_URL=http://localhost:11434' >> ~/.bash_profile
echo 'export ANTHROPIC_AUTH_TOKEN=sk-local-model' >> ~/.bash_profile
echo 'export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1' >> ~/.bash_profile
echo 'export DISABLE_PROMPT_CACHING=1' >> ~/.bash_profile
source ~/.bash_profile
```

**Launchd (permanent - auto-start):**
Create `~/Library/LaunchAgents/com.anthropic.claude-code.plist`:
```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.anthropic.claude-code</string>
    <key>EnvironmentVariables</key>
    <dict>
        <key>ANTHROPIC_BASE_URL</key>
        <string>http://localhost:11434</string>
        <key>ANTHROPIC_AUTH_TOKEN</key>
        <string>sk-local-model</string>
        <key>CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC</key>
        <string>1</string>
        <key>DISABLE_PROMPT_CACHING</key>
        <string>1</string>
    </dict>
    <key>ProgramArguments</key>
    <array>
        <string>/usr/local/bin/claude-code</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
</dict>
</plist>
```

#### Docker/Container Environment

If running Claude Code in a container:

```dockerfile
FROM ubuntu:latest

# Install Claude Code
RUN apt-get update && apt-get install -y claude-code

# Set environment variables
ENV ANTHROPIC_BASE_URL=http://claude-proxy:11434
ENV ANTHROPIC_AUTH_TOKEN=sk-local-model
ENV CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1
ENV DISABLE_PROMPT_CACHING=1

CMD ["claude-code"]
```

#### Verify Configuration

After setting environment variables, verify Claude Code is using your proxy:

```bash
# Check environment variables are set
echo $ANTHROPIC_BASE_URL
echo $ANTHROPIC_AUTH_TOKEN

# Check proxy is responding
curl http://localhost:11434/health

# Run Claude Code - it should now use local llama.cpp
claude-code
```

#### Application Code

If integrating programmatically in Python/Go/etc:

**Python:**
```python
import os
from anthropic import Anthropic

client = Anthropic(
    api_key=os.getenv("ANTHROPIC_AUTH_TOKEN", "sk-local-model"),
    base_url=os.getenv("ANTHROPIC_BASE_URL", "http://localhost:11434"),
)

response = client.messages.create(
    model="llama2",
    max_tokens=1024,
    messages=[{"role": "user", "content": "Hello!"}]
)
```

**Go:**
```go
package main

import (
	"os"
	"github.com/anthropics/sdk-go"
)

func main() {
	client := sdk.NewClient(
		sdk.WithAPIKey(os.Getenv("ANTHROPIC_AUTH_TOKEN")),
		sdk.WithBaseURL(os.Getenv("ANTHROPIC_BASE_URL")),
	)
	// Use client...
}
```

#### Port Configuration

The proxy listens on `localhost:11434` by default (as set in `config.json`). Update environment variables if you've configured a different port:

```bash
# If proxy is on port 8080
export ANTHROPIC_BASE_URL=http://localhost:8080

# If proxy is on a different machine
export ANTHROPIC_BASE_URL=http://192.168.1.100:11434
```

## Endpoint Mapping

By default, the proxy maps:

| Claude API | llama.cpp |
|-----------|-----------|
| POST /v1/messages | POST /v1/chat/completions |
| GET /v1/models | GET /v1/models |

Customize endpoint mapping in `routes` section of `config.json`.

## Logging

All requests and responses are logged with timestamps. Log format depends on configuration:

**JSON format:**
```json
{"timestamp":"2026-06-20T12:34:56Z","type":"request","method":"POST","path":"/v1/messages","remote":"127.0.0.1:54321","body_size":256}
{"timestamp":"2026-06-20T12:34:57Z","type":"response","status_code":200,"path":"/v1/messages"}
```

**Text format:**
```
[REQUEST] POST /v1/messages 127.0.0.1:54321 (size: 256)
[RESPONSE] /v1/messages -> 200
```

## Troubleshooting

### Connection refused
- Verify llama.cpp is running on the configured upstream URL
- Check firewall rules
- Ensure the IP and port are correct in `config.json`

### Timeouts
- Increase `request_timeout_seconds` in `config.json` for long-running requests
- Check network connectivity to llama.cpp instance

### Authorization errors
- Set `claude_api_key_required: false` if not using authentication
- Set `pass_through_auth_headers: true` if llama.cpp requires authentication

## Performance Tips

1. **Tune timeouts** based on your model's inference speed
2. **Use persistent connections** by keeping clients alive
3. **Monitor logs** to identify slow endpoints
4. **Use JSON logging** for efficient log processing

## Advanced Configuration

### Custom Upstream Authentication

To add custom authentication to upstream requests, modify the proxy director in code:

```go
proxy.Director = func(req *http.Request) {
    // Add custom auth
    req.Header.Set("Authorization", "Bearer your-token")
}
```

### Request/Response Transformation

To transform request/response bodies, modify the `ModifyResponse` function or add custom middleware.

## License

MIT
