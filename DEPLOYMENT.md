# Deployment Guide

## Quick Start

### Option 1: Run locally (Windows/macOS/Linux)

```bash
# Build
go build -o claude-proxy .

# Run
./claude-proxy
```

The proxy will start on `http://localhost:8080`

### Option 2: Docker

```bash
# Build the image
docker build -t claude-proxy .

# Run
docker run -d \
  --name claude-proxy \
  -p 8080:8080 \
  -v $(pwd)/config.json:/app/config.json:ro \
  claude-proxy
```

### Option 3: Docker Compose (with llama.cpp)

```bash
# Start both proxy and llama
docker-compose up -d

# View logs
docker-compose logs -f claude-proxy
```

## Production Deployment

### Linux (systemd)

1. Create user:
```bash
sudo useradd -r -s /bin/false claude-proxy
```

2. Install binary:
```bash
sudo mkdir -p /opt/claude-proxy
sudo cp claude-proxy /opt/claude-proxy/
sudo cp config.json /opt/claude-proxy/
sudo chown -R claude-proxy:claude-proxy /opt/claude-proxy
sudo chmod 750 /opt/claude-proxy
```

3. Install service:
```bash
sudo cp claude-proxy.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable claude-proxy
sudo systemctl start claude-proxy
```

4. Check status:
```bash
sudo systemctl status claude-proxy
sudo journalctl -u claude-proxy -f
```

### Kubernetes

Example deployment manifest:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: claude-proxy-config
data:
  config.json: |
    {
      "proxy": {
        "listen_addr": "0.0.0.0",
        "listen_port": 8080,
        "upstream_url": "http://llama-service:11434"
      }
    }
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: claude-proxy
spec:
  replicas: 1
  selector:
    matchLabels:
      app: claude-proxy
  template:
    metadata:
      labels:
        app: claude-proxy
    spec:
      containers:
      - name: claude-proxy
        image: claude-proxy:latest
        ports:
        - containerPort: 8080
        volumeMounts:
        - name: config
          mountPath: /app/config.json
          subPath: config.json
        livenessProbe:
          httpGet:
            path: /health
            port: 8080
          initialDelaySeconds: 10
          periodSeconds: 30
        readinessProbe:
          httpGet:
            path: /health
            port: 8080
          initialDelaySeconds: 5
          periodSeconds: 10
      volumes:
      - name: config
        configMap:
          name: claude-proxy-config
---
apiVersion: v1
kind: Service
metadata:
  name: claude-proxy
spec:
  selector:
    app: claude-proxy
  ports:
  - port: 80
    targetPort: 8080
  type: ClusterIP
```

Deploy with:
```bash
kubectl apply -f claude-proxy-deployment.yaml
```

## Configuration for Different Environments

### Development

Use `config.example.dev.json`:
- Debug logging
- Local llama instance
- Higher timeouts
- No auth required

```bash
cp config.example.dev.json config.json
```

### Production

Use `config.example.prod.json`:
- Info-level logging
- Remote llama instance
- Standard timeouts
- Auth headers required

```bash
cp config.example.prod.json config.json
# Edit upstream_url for your environment
```

## Network Configuration

### If llama is on a different machine

Update `config.json`:
```json
{
  "proxy": {
    "upstream_url": "http://10.10.0.200:11434"
  }
}
```

### If behind a reverse proxy (nginx)

```nginx
server {
    listen 80;
    server_name claude-proxy.example.com;

    location / {
        proxy_pass http://localhost:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_connect_timeout 60s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
    }
}
```

## Monitoring

### Health Check

```bash
curl http://localhost:8080/health
```

Response indicates proxy and upstream status.

### Log Monitoring

**JSON format** (production):
```bash
tail -f /var/log/claude-proxy.log | jq '.type == "error"'
```

**Text format** (development):
```bash
tail -f /var/log/claude-proxy.log | grep ERROR
```

### Systemd Logs

```bash
journalctl -u claude-proxy -f
journalctl -u claude-proxy --since "1 hour ago"
journalctl -u claude-proxy -p err
```

## Performance Tuning

### For long-running requests (fine-tuning, etc.)

```json
{
  "proxy": {
    "request_timeout_seconds": 600,
    "idle_timeout_seconds": 120
  }
}
```

### For high concurrency

Run multiple instances behind a load balancer and adjust OS limits:

```bash
# Increase file descriptors
ulimit -n 65536

# Increase network backlog
sudo sysctl -w net.core.somaxconn=4096
```

## Security Considerations

1. **Firewall**: Restrict access to the proxy
```bash
sudo ufw allow from 127.0.0.1 to any port 8080
```

2. **Authentication**: Enable `claude_api_key_required` in production

3. **TLS**: Use reverse proxy (nginx) for HTTPS termination

4. **Network**: Use private networks for llama instance communication

## Troubleshooting

### Proxy won't start
```bash
# Check config syntax
cat config.json | jq .

# Check port is available
lsof -i :8080
```

### Connection to llama fails
```bash
# Test llama connectivity
curl http://10.10.0.200:11434/api/tags

# Check network
ping 10.10.0.200
```

### High latency
- Check llama instance load
- Increase timeout values
- Verify network connectivity
- Check proxy logs for errors

### Out of memory
- Adjust request timeout (kill long requests)
- Monitor llama instance memory
- Consider request queuing
