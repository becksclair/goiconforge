#!/usr/bin/env python3
"""
Test script to verify MCP tool parameter descriptions are clear and helpful
"""
import json
import subprocess
import sys
import os

def send_json_request(proc, request_id, method, params=None):
    """Send a JSON-RPC request to the MCP server process"""
    request = {
        "jsonrpc": "2.0",
        "id": request_id,
        "method": method
    }
    if params:
        request["params"] = params
    
    request_json = json.dumps(request) + "\n"
    proc.stdin.write(request_json.encode())
    proc.stdin.flush()
    
    # Read response
    try:
        response_line = proc.stdout.readline()
        if response_line:
            return json.loads(response_line.decode().strip())
    except Exception as e:
        print(f"❌ Error reading response: {e}")
    
    return None

def main():
    print("🔍 Testing MCP parameter descriptions...")
    
    # Build the server
    try:
        subprocess.run(["go", "build", "-o", "goiconforge", "./cmd/goiconforge"], 
                      check=True, cwd=".")
    except subprocess.CalledProcessError:
        print("❌ Failed to build MCP server")
        sys.exit(1)
    
    # Start MCP server process
    try:
        proc = subprocess.Popen(
            ["./goiconforge", "mcp"],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            cwd="."
        )
        
        # Initialize
        init_response = send_json_request(proc, 1, "initialize", {
            "protocolVersion": "2024-11-05",
            "capabilities": {},
            "clientInfo": {"name": "test-client", "version": "1.0.0"}
        })
        
        if not init_response or "error" in init_response:
            print("❌ Initialize failed")
            return
        
        # List tools and check descriptions
        tools_response = send_json_request(proc, 2, "tools/list", {})
        
        if tools_response and "result" in tools_response:
            tools = tools_response["result"].get("tools", [])
            print(f"✅ Found {len(tools)} tools with updated descriptions:\n")
            
            for tool in tools:
                print(f"🔧 **{tool['name']}**")
                print(f"   Description: {tool.get('description', 'No description')}")
                
                # Show parameter descriptions
                schema = tool.get("inputSchema", {})
                properties = schema.get("properties", {})
                required = schema.get("required", [])
                
                if properties:
                    print("   Parameters:")
                    for param_name, param_info in properties.items():
                        is_required = "✅ Required" if param_name in required else f"Optional (default: {param_info.get('default', 'none')})"
                        print(f"     • {param_name}: {is_required}")
                        print(f"       {param_info.get('description', 'No description')}")
                
                print()  # Empty line between tools
        
    except Exception as e:
        print(f"❌ Error running test: {e}")
    finally:
        if 'proc' in locals():
            proc.terminate()
            proc.wait(timeout=5)

if __name__ == "__main__":
    main()