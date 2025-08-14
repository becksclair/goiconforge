#!/usr/bin/env python3
"""
Simple Python script to test MCP server directly with JSON-RPC over stdin/stdout
"""
import json
import subprocess
import sys
import os
import time
from pathlib import Path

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
    print(f"→ Sending: {method}")
    print(f"  Request: {request_json.strip()}")
    
    proc.stdin.write(request_json.encode())
    proc.stdin.flush()
    
    # Read response (with timeout)
    response = None
    try:
        # Try to read with a timeout
        import select
        ready, _, _ = select.select([proc.stdout], [], [], 120)  # 120 second timeout for image generation
        
        if ready:
            response_line = proc.stdout.readline()
            if response_line:
                raw_response = response_line.decode().strip()
                print(f"← Raw response: {raw_response}")
                response = json.loads(raw_response)
                print(f"← Parsed response: {json.dumps(response, indent=2)}")
            else:
                print("❌ Empty response received")
        else:
            print("❌ Response timeout (120s)")
            
        # Also check stderr for any error messages
        if proc.stderr:
            import fcntl
            import os
            # Make stderr non-blocking
            fd = proc.stderr.fileno()
            fl = fcntl.fcntl(fd, fcntl.F_GETFL)
            fcntl.fcntl(fd, fcntl.F_SETFL, fl | os.O_NONBLOCK)
            try:
                stderr_data = proc.stderr.read()
                if stderr_data:
                    print(f"📝 Stderr: {stderr_data.decode().strip()}")
            except:
                pass  # No stderr data available
                
    except json.JSONDecodeError as e:
        print(f"❌ Failed to parse JSON response: {e}")
        print(f"   Raw response: {response_line if 'response_line' in locals() else 'None'}")
    except Exception as e:
        print(f"❌ Error reading response: {e}")
    
    return response

def main():
    # Check API key
    if not os.getenv("OPENAI_API_KEY"):
        print("❌ OPENAI_API_KEY environment variable is not set")
        sys.exit(1)
    
    print("🚀 Testing MCP server directly with Python script")
    
    # Create test directory
    test_dir = Path(f"/tmp/mcp_test_{int(time.time())}")
    test_dir.mkdir(parents=True, exist_ok=True)
    output_file = test_dir / "test_icon.png"
    
    print(f"📁 Test directory: {test_dir}")
    print(f"📄 Output file: {output_file}")
    
    # Build the server
    print("\n🔨 Building MCP server...")
    try:
        subprocess.run(["go", "build", "-o", "goiconforge", "./cmd/goiconforge"], 
                      check=True, cwd=".")
    except subprocess.CalledProcessError:
        print("❌ Failed to build MCP server")
        sys.exit(1)
    
    # Start MCP server process
    print("\n📡 Starting MCP server process...")
    try:
        proc = subprocess.Popen(
            ["./goiconforge", "mcp"],  # Need "mcp" argument to run in MCP mode
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            cwd="."
        )
        
        print("✅ MCP server process started")
        
        # 1. Initialize
        print("\n1️⃣ Initializing...")
        init_response = send_json_request(proc, 1, "initialize", {
            "protocolVersion": "2024-11-05",
            "capabilities": {},
            "clientInfo": {
                "name": "test-client",
                "version": "1.0.0"
            }
        })
        
        if not init_response or "error" in init_response:
            print("❌ Initialize failed")
            return
        
        # 2. List tools
        print("\n2️⃣ Listing tools...")
        tools_response = send_json_request(proc, 2, "tools/list", {})
        
        if tools_response and "result" in tools_response:
            tools = tools_response["result"].get("tools", [])
            print(f"✅ Found {len(tools)} tools")
            for tool in tools:
                print(f"   - {tool['name']}: {tool.get('description', 'No description')}")
        
        # 3. Generate master PNG (the test that was timing out)
        print("\n3️⃣ Testing generate_master_png (this may take 60+ seconds)...")
        print("⏱️ Starting timer...")
        start_time = time.time()
        
        generate_response = send_json_request(proc, 3, "tools/call", {
            "name": "generate_master_png",
            "arguments": {
                "prompt": "a simple red circle icon",
                "output_path": str(output_file),
                "quality": "high",
                "background": "transparent",
                "size": 1024
            }
        })
        
        end_time = time.time()
        duration = end_time - start_time
        print(f"⏱️ Request completed in {duration:.2f} seconds")
        
        if generate_response:
            if "error" in generate_response:
                print(f"❌ Generate failed: {generate_response['error']}")
            elif "result" in generate_response:
                print("✅ Generate completed successfully")
                result = generate_response["result"]
                if isinstance(result, list) and result:
                    content = result[0]
                    if content.get("type") == "text":
                        try:
                            result_data = json.loads(content["text"])
                            print(f"   Status: {result_data.get('status')}")
                            print(f"   Output: {result_data.get('output_path')}")
                            print(f"   Size: {result_data.get('size')}")
                        except:
                            print(f"   Raw result: {content['text']}")
        
        # Check if file was created
        if output_file.exists():
            file_size = output_file.stat().st_size
            print(f"✅ Output file created: {output_file} ({file_size:,} bytes)")
        else:
            print(f"❌ Output file not found: {output_file}")
        
    except Exception as e:
        print(f"❌ Error running test: {e}")
    finally:
        # Clean up process
        if 'proc' in locals():
            proc.terminate()
            proc.wait(timeout=5)
        
    print("\n🏁 Test completed")

if __name__ == "__main__":
    main()