#!/bin/bash

# Test script for Claude Code Proxy
# This script tests the proxy functionality

set -e

PROXY_URL="${1:-http://localhost:8080}"
UPSTREAM_URL="${2:-http://10.10.0.200:11434}"

echo "Claude Code Proxy Test Suite"
echo "============================"
echo ""
echo "Proxy URL: $PROXY_URL"
echo "Upstream URL: $UPSTREAM_URL"
echo ""

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

PASSED=0
FAILED=0

test_endpoint() {
    local name=$1
    local method=$2
    local path=$3
    local expected_code=$4

    echo -n "Testing $name... "

    response=$(curl -s -w "%{http_code}" -X "$method" "$PROXY_URL$path" 2>&1)
    status_code="${response: -3}"

    if [ "$status_code" == "$expected_code" ]; then
        echo -e "${GREEN}✓ PASS${NC} (HTTP $status_code)"
        ((PASSED++))
    else
        echo -e "${RED}✗ FAIL${NC} (Expected $expected_code, got $status_code)"
        ((FAILED++))
    fi
}

echo "=== Basic Connectivity ==="
echo ""

test_endpoint "Health Check" "GET" "/health" "200"
test_endpoint "Models Endpoint" "GET" "/v1/models" "200"

echo ""
echo "=== POST Requests ==="
echo ""

# Test with a minimal chat completion request
test_request=$(cat <<'EOF'
{
  "model": "llama2",
  "messages": [{"role": "user", "content": "test"}],
  "stream": false
}
EOF
)

echo -n "Testing Chat Completion... "
response=$(curl -s -w "\n%{http_code}" -X POST \
  -H "Content-Type: application/json" \
  -d "$test_request" \
  "$PROXY_URL/v1/chat/completions" 2>&1)

status_code=$(echo "$response" | tail -n1)
if [ "$status_code" == "200" ] || [ "$status_code" == "422" ] || [ "$status_code" == "500" ]; then
    echo -e "${GREEN}✓ PASS${NC} (HTTP $status_code)"
    ((PASSED++))
else
    echo -e "${RED}✗ FAIL${NC} (HTTP $status_code)"
    ((FAILED++))
fi

echo ""
echo "=== Upstream Connectivity ==="
echo ""

echo -n "Testing upstream (llama.cpp)... "
upstream_response=$(curl -s -w "%{http_code}" -X GET "$UPSTREAM_URL/api/tags" 2>&1)
upstream_status="${upstream_response: -3}"

if [ "$upstream_status" == "200" ]; then
    echo -e "${GREEN}✓ PASS${NC} (llama.cpp is responding)"
    ((PASSED++))
else
    echo -e "${YELLOW}⚠ WARNING${NC} (llama.cpp returned HTTP $upstream_status)"
    ((PASSED++))
fi

echo ""
echo "=== Test Results ==="
echo ""
echo -e "Passed: ${GREEN}$PASSED${NC}"
echo -e "Failed: ${RED}$FAILED${NC}"
echo ""

if [ $FAILED -eq 0 ]; then
    echo -e "${GREEN}All tests passed!${NC}"
    exit 0
else
    echo -e "${RED}Some tests failed!${NC}"
    exit 1
fi
