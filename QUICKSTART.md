# Quick Start Guide

Get the Claude Code proxy running in 5 minutes.

## Prerequisites

- Go 1.21+ (for building from source)
- OR Docker (for containerized deployment)
- A running llama.cpp instance (at `http://10.10.0.200:11434` by default)

## Option 1: Run from Source (Recommended for Development)

### 1. Build the proxy

**On Windows:**
```cmd
setup.bat
```

**On Linux/macOS:**
```bash
chmod +x setup.sh
./setup.sh
```

**Manual build:**
```bash
go build -o claude-proxy .
```

### 2. Start the proxy

**Windows:**
```cmd
claude-proxy.exe
```

**Linux/macOS:**
```bash
./claude-proxy
```

You should see:
```
Starting Claude Code proxy
Listening on 127.0.0.1:8080
Upstream: http://10.10.0.200:11434
Proxy server started successfully
```

### 3. Test it

```bash
curl http://localhost:8080/health
```

Expected response:
```json
{
  "status": "ok",
  "upstream": "http://10.10.0.200:11434",
  "timestamp": "2026-06-20T12:34:56Z"
}
```

## Option 2: Docker

### 1. Build image

```bash
docker build -t claude-proxy .
```

### 2. Run container

```bash
docker run -d \
  --name claude-proxy \
  -p 8080:8080 \
  -v $(pwd)/config.json:/app/config.json:ro \
  claude-proxy
```

### 3. Check logs

```bash
docker logs -f claude-proxy
```

## Option 3: Docker Compose (with llama.cpp)

Start both proxy and llama.cpp:

```bash
docker-compose up -d
```

View logs:
```bash
docker-compose logs -f claude-proxy
docker-compose logs -f llama
```

## Configuration

Edit `config.json` to change settings:

- **Port**: Change `listen_port` (default: `8080`)
- **Upstream**: Change `upstream_url` (default: `http://10.10.0.200:11434`)
- **Timeouts**: Adjust `request_timeout_seconds` and `idle_timeout_seconds`
- **Logging**: Change `level` and `format`

Example: Listen on all interfaces on port 3000

```json
{
  "proxy": {
    "listen_addr": "0.0.0.0",
    "listen_port": 3000,
    "upstream_url": "http://10.10.0.200:11434"
  }
}
```

## Using with Claude Code

### Option A: Environment Variable

```bash
export CLAUDE_API_URL=http://localhost:8080
# Run Claude Code or your app
```

### Option B: Application Configuration

In your Go code:
```go
client := claude.NewClient(
    claude.WithAPIURL("http://localhost:8080"),
)
```

### Option C: Direct HTTP

Point your HTTP client to:
```
http://localhost:8080/v1/messages
```

## Verify It Works

Run the test suite:

```bash
chmod +x test.sh
./test.sh
```

Or manually:

```bash
# Test health check
curl http://localhost:8080/health

# Test models endpoint
curl http://localhost:8080/v1/models

# Test chat completion
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama2",
    "messages": [{"role": "user", "content": "Hello"}]
  }'
```

## Common Issues

### Port already in use
Change the port in `config.json` or kill the process using it:

**Windows:**
```cmd
netstat -ano | findstr :8080
taskkill /PID <PID> /F
```

**Linux/macOS:**
```bash
lsof -i :8080
kill -9 <PID>
```

### Can't connect to llama.cpp
Verify llama is running and accessible:

```bash
curl http://10.10.0.200:11434/api/tags
```

If it fails, check:
- Firewall rules
- Network connectivity
- llama.cpp service status
- Correct IP/port in `config.json`

### High memory usage
llama.cpp may be memory-intensive. Increase system limits or use smaller models.

## Next Steps

1. **Read** `README.md` for detailed documentation
2. **Review** `DEPLOYMENT.md` for production setup
3. **Customize** `config.json` for your needs
4. **Check** logs with appropriate logging level

## Example Configurations

### Development (Local Testing)

```bash
cp config.example.dev.json config.json
./claude-proxy
```

### Production (Remote llama)

```bash
cp config.example.prod.json config.json
# Edit config.json with your llama IP/port
./claude-proxy
```

## Need Help?

- Check `README.md` for full documentation
- Review logs: `./claude-proxy` shows output in terminal
- Test connectivity: `curl -v http://localhost:8080/health`
- Verify config: `cat config.json | jq .` (requires `jq`)

## Success!

Your Claude Code proxy is now forwarding requests to llama.cpp! 🚀
