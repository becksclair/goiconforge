#!/bin/bash
set -e

echo "Testing MCP server directly with JSON requests..."

# Check if OPENAI_API_KEY is set
if [ -z "$OPENAI_API_KEY" ]; then
    echo "❌ OPENAI_API_KEY environment variable is not set"
    echo "   Set it with: export OPENAI_API_KEY=your_api_key_here"
    exit 1
fi

# Build the server
echo "Building MCP server..."
go build -o goiconforge ./cmd/goiconforge

# Create test output directory
TEST_DIR="/tmp/mcp_test_$(date +%s)"
mkdir -p "$TEST_DIR"
echo "Test output directory: $TEST_DIR"

# Create a temporary script for sending JSON requests
cat > /tmp/test_mcp_requests.json << 'EOF'
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test-client","version":"1.0.0"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"generate_master_png","arguments":{"prompt":"a simple blue circle icon","output_path":"TEST_DIR/test_output.png","quality":"high","background":"transparent","size":1024}}}
EOF

# Replace TEST_DIR placeholder with actual directory
sed -i "s|TEST_DIR|$TEST_DIR|g" /tmp/test_mcp_requests.json

echo ""
echo "🚀 Testing MCP server with direct JSON requests..."
echo "📁 Output will be saved to: $TEST_DIR/test_output.png"
echo ""

# Function to send requests and capture responses
test_mcp_server() {
    local timeout_duration=120  # 2 minutes timeout
    
    echo "Starting MCP server and sending test requests (timeout: ${timeout_duration}s)..."
    
    # Start the server in background and send requests
    (
        # Send each request line by line with small delays
        while IFS= read -r line; do
            echo "$line"
            sleep 0.1
        done < /tmp/test_mcp_requests.json
        
        # Keep the connection open for a bit to see responses
        sleep 2
    ) | timeout ${timeout_duration}s ./goiconforge 2>&1 | while IFS= read -r line; do
        echo "MCP Response: $line"
        
        # Check for specific responses
        if echo "$line" | grep -q '"error"'; then
            echo "❌ Error detected in response"
        elif echo "$line" | grep -q '"status":"success"'; then
            echo "✅ Success detected in response"
        fi
    done
}

# Run the test
echo "Sending initialize, list tools, and generate_master_png requests..."
echo "This may take up to 2 minutes for image generation..."
echo ""

test_mcp_server

echo ""
echo "Test completed. Checking for output file..."

if [ -f "$TEST_DIR/test_output.png" ]; then
    file_size=$(ls -lh "$TEST_DIR/test_output.png" | awk '{print $5}')
    echo "✅ Output file generated successfully: $TEST_DIR/test_output.png ($file_size)"
    echo "   You can open it with: open '$TEST_DIR/test_output.png'"
else
    echo "❌ Output file not found at: $TEST_DIR/test_output.png"
    echo "   Listing test directory contents:"
    ls -la "$TEST_DIR/" || echo "   Directory not found"
fi

echo ""
echo "Cleaning up temporary files..."
rm -f /tmp/test_mcp_requests.json

echo "Direct MCP server test completed."