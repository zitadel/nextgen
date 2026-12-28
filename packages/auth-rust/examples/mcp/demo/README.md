# To-do demo

The data of the MCP example: the login users in `mock.json`, the policy model in `model.json` and its tuples in `tuples.json`, the Docker services in `compose.yaml`, and the scenario in `todo.py`. `seed.sh` loads the policy into OpenFGA, and `run.sh` starts everything for the `make` targets in [the MCP example](../README.md).

You need Docker, Python 3 and Rust. The users are `alice` and `bob`. Alice owns the groceries list, and Bob owns the work list and can edit the groceries list.

Run `make demo` in the `examples/mcp` folder for the guided run, or `python3 todo.py` in this folder while the servers run. The [guide](../../../docs/mcp.md) explains each rule.
