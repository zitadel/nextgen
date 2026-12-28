using System.Security.Claims;
using System.Text.Json.Nodes;
using ModelContextProtocol.Protocol;
using ModelContextProtocol.Server;
using Zitadel.Auth;
using Zitadel.Auth.AspNetCore;
using Zitadel.Auth.Mcp;

// The address is the same for the demo server of every language.
const string resource = "http://localhost:3002/mcp";

var endpoint = Environment.GetEnvironmentVariable("AUTHZEN_ENDPOINT");
if (string.IsNullOrEmpty(endpoint)) throw new InvalidOperationException("AUTHZEN_ENDPOINT is not set.");

// The time limit also counts for the questions to the decision point.
var auth = new ZitadelAuth(ZitadelAuthConfig.FromEnv(), new() { Timeout = TimeSpan.FromSeconds(3) });
var todos = new Todos();

// Asks whether the caller has the permission on the list of the call.
static JsonObject OnList(string action) => ZitadelPolicy.Authorize(action, "list", ZitadelPolicy.Arg("listId"));

McpServerTool Tool(string name, string description, Delegate run, JsonObject? meta = null) =>
    McpServerTool.Create(run, new() { Name = name, Description = description, Meta = meta });

var builder = WebApplication.CreateBuilder(args);
builder.Services.AddMcpServer(o => o.ServerInfo = new() { Name = "todo-demo", Version = "1" })
    .WithHttpTransport()
    .WithTools(
    [
        Tool("whoami", "Says who you are.", (ClaimsPrincipal user) => user.FindFirstValue("sub") ?? "nobody"),
        Tool("list_todos", "Lists the to-dos of all lists.", () => todos.Lines(), ZitadelPolicy.RequireScopes("todos:read")),
        Tool("add_todo", "Adds a to-do. Editors of the list can do this.",
            (string listId, string title) => todos.Add(listId, title), OnList("can_add_todo")),
        Tool("delete_todo", "Deletes a to-do. Owners of the list can do this.",
            (string listId, string todoId) => todos.Delete(listId, todoId), OnList("can_delete_todo")),
    ]);

var app = builder.Build();
app.UseZitadelMcp("/mcp", server => new ZitadelMcpEndpoint(auth, server, new()
{
    ResourceUrl = ZitadelResourceUrl.From(resource),
    // The demo shows its tools before the login. A call still needs what its rule asks for.
    VisibleToEveryone = true,
    // A direct call to OpenFGA needs encoded IDs.
    Decider = new ZitadelAuthZenDecider(auth, endpoint, idEncoding: ZitadelIdEncoding.OpenFga),
}));
app.MapMcp("/mcp");
app.Run("http://localhost:3002");

/// <summary>The to-do lists.</summary>
internal sealed class Todos
{
    private readonly Lock _gate = new();
    private readonly Dictionary<string, Dictionary<string, string>> _lists = new()
    {
        ["groceries"] = new() { ["g1"] = "Buy milk" },
        ["work"] = new() { ["w1"] = "Write the report" },
    };
    private int _next;

    private static CallToolResult Answer(string text, bool failed = false) =>
        new() { IsError = failed, Content = [new TextContentBlock { Text = text }] };

    public string Lines()
    {
        lock (_gate) return string.Join('\n', _lists.SelectMany(l => l.Value.Select(t => $"{l.Key} {t.Key} {t.Value}")));
    }

    public CallToolResult Add(string list, string title)
    {
        lock (_gate)
        {
            if (!_lists.TryGetValue(list, out var titles)) return Answer($"there is no list {list}", failed: true);
            var id = $"todo-{++_next}";
            titles[id] = title;
            return Answer($"added {id} to {list}");
        }
    }

    /// <summary>The endpoint only checked the list, so a to-do of another list must not be found.</summary>
    public CallToolResult Delete(string list, string id)
    {
        lock (_gate)
        {
            if (!_lists.TryGetValue(list, out var titles) || !titles.Remove(id))
                return Answer($"to-do {id} is not in list {list}", failed: true);
            return Answer($"deleted {id} from {list}");
        }
    }
}
