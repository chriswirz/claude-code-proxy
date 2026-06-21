#!/bin/bash
set -e

echo "Claude Code Proxy Setup"
echo "======================="
echo ""

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Check if Go is installed
if ! command -v go &> /dev/null; then
    echo -e "${RED}Error: Go is not installed${NC}"
    echo "Please install Go 1.21 or later from https://golang.org/doc/install"
    exit 1
fi

echo -e "${GREEN}✓ Go is installed$(go version)${NC}"
echo ""

# Build the binary
echo "Building proxy..."
if go build -o claude-proxy .; then
    echo -e "${GREEN}✓ Build successful${NC}"
else
    echo -e "${RED}✗ Build failed${NC}"
    exit 1
fi
echo ""

# Check configuration
if [ ! -f "config.json" ]; then
    echo -e "${YELLOW}! config.json not found, using default${NC}"
    echo "Creating config.json..."
    cat > config.json << 'EOF'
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
EOF
    echo -e "${GREEN}✓ config.json created${NC}"
else
    echo -e "${GREEN}✓ config.json exists${NC}"
fi
echo ""

# Test the configuration
echo "Validating configuration..."
if jq . config.json > /dev/null 2>&1; then
    echo -e "${GREEN}✓ Configuration is valid JSON${NC}"
else
    echo -e "${RED}✗ Configuration file is invalid JSON${NC}"
    exit 1
fi
echo ""

# Installation options
echo "Setup complete! Choose what to do next:"
echo ""
echo "1. Run now:        ./claude-proxy"
echo "2. Docker build:   docker build -t claude-proxy ."
echo "3. Docker compose: docker-compose up"
echo "4. Install as service (Linux): sudo bash -c 'cp claude-proxy /usr/local/bin/ && cp claude-proxy.service /etc/systemd/system/ && systemctl daemon-reload && systemctl enable claude-proxy'"
echo ""
echo "Configuration file: config.json"
echo "Upstream URL: $(jq -r '.proxy.upstream_url' config.json)"
echo "Listen address: $(jq -r '.proxy.listen_addr' config.json):$(jq -r '.proxy.listen_port' config.json)"
echo ""
echo -e "${GREEN}Ready to start!${NC}"
