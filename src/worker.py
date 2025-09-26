#!/usr/bin/env python3
import asyncio
import argparse
import random
import logging
from datetime import datetime
from fastapi import FastAPI, HTTPException
from pydantic import BaseModel
import uvicorn

class WorkRequest(BaseModel):
    """Simple work request"""
    data: str = "work"

class WorkResponse(BaseModel):
    """Simple work response"""
    status: str
    message: str
    timestamp: int

class Worker:
    def __init__(self, error_rate: float = 0.0, healthy_time: int = 60, unhealthy_time: int = 10):
        self.error_rate = error_rate
        self.healthy_time = healthy_time
        self.unhealthy_time = unhealthy_time
        self.is_healthy = True  # Start in healthy state
        self.app = FastAPI(title="Worker API", version="1.0.0")
        self.setup_routes()

        # Register startup event to start health cycling
        if healthy_time > 0 and unhealthy_time > 0:
            @self.app.on_event("startup")
            async def startup_event():
                asyncio.create_task(self.cycle_health_state())

    def setup_routes(self):
        @self.app.post("/work")
        async def work_endpoint(request: WorkRequest):
            """Handle work requests with health-based behavior"""

            # Only generate errors during unhealthy state
            if not self.is_healthy and random.random() < self.error_rate:
                raise HTTPException(
                    status_code=500,
                    detail={
                        "error": "worker unhealthy",
                        "message": "Worker is in unhealthy state"
                    }
                )

            # In healthy state, add random delay
            if self.is_healthy:
                delay = random.uniform(1.0, 2.0)  # Random delay between 1-2 seconds
                await asyncio.sleep(delay)

            # Return successful response
            return WorkResponse(
                status="success",
                message=f"Work completed: {request.data}",
                timestamp=int(datetime.now().timestamp())
            )

    async def cycle_health_state(self):
        """Cycle between healthy and unhealthy states"""
        while True:
            try:
                # Healthy state
                self.is_healthy = True
                print(f"[{datetime.now().strftime('%Y-%m-%d %H:%M:%S')}] Health state: HEALTHY for {self.healthy_time}s")
                await asyncio.sleep(self.healthy_time)

                # Unhealthy state
                self.is_healthy = False
                print(f"[{datetime.now().strftime('%Y-%m-%d %H:%M:%S')}] Health state: UNHEALTHY for {self.unhealthy_time}s (error_rate={self.error_rate})")
                await asyncio.sleep(self.unhealthy_time)

            except asyncio.CancelledError:
                break
            except Exception as e:
                print(f"Error in health state cycling: {e}")
                await asyncio.sleep(1)  # Brief pause before retrying

def main():
    parser = argparse.ArgumentParser(description='Simple worker server with health states')
    parser.add_argument('--host', default='localhost', help='Host to bind to (default: localhost)')
    parser.add_argument('--port', type=int, default=8000, help='Port to bind to (default: 8000)')
    parser.add_argument('--error-rate', type=float, default=0.0, help='Probability of returning 500 error during unhealthy state (0.0-1.0, default: 0.0)')
    parser.add_argument('--healthy-time', type=int, default=60, help='Time in seconds for healthy state (default: 60)')
    parser.add_argument('--unhealthy-time', type=int, default=10, help='Time in seconds for unhealthy state (default: 10)')
    args = parser.parse_args()

    if not (0.0 <= args.error_rate <= 1.0):
        parser.error("--error-rate must be between 0.0 and 1.0")

    worker = Worker(error_rate=args.error_rate,
                   healthy_time=args.healthy_time, unhealthy_time=args.unhealthy_time)

    print(f"Worker API server starting on http://{args.host}:{args.port}")
    print(f"Configuration: error_rate={args.error_rate}")
    print(f"Health cycling: healthy_time={args.healthy_time}s, unhealthy_time={args.unhealthy_time}s")
    print(f"Try: curl -X POST http://{args.host}:{args.port}/work \\")
    print("  -H 'Content-Type: application/json' \\")
    print("  -d '{\"data\": \"test work\"}'")
    print("Or visit: http://localhost:8000/docs for Swagger UI")

    # Configure logging with timestamp
    log_config = uvicorn.config.LOGGING_CONFIG
    log_config["formatters"]["access"]["fmt"] = "%(asctime)s %(levelprefix)s %(client_addr)s - \"%(request_line)s\" %(status_code)s"
    log_config["formatters"]["default"]["fmt"] = "%(asctime)s %(levelprefix)s %(message)s"

    uvicorn.run(worker.app, host=args.host, port=args.port, log_config=log_config)

if __name__ == "__main__":
    main()