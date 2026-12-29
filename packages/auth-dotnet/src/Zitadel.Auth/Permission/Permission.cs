namespace Zitadel.Auth;

public sealed record ZitadelAction
{
    private ZitadelAction(string value) => Value = value;
    public string Value { get; }
    public static ZitadelAction From(string value) => new(Text.Required(value, "action"));
    public override string ToString() => Value;
}

public sealed record ZitadelObjectRef
{
    public ZitadelObjectRef(string type, string id)
    {
        Type = Text.Required(type, "object");
        Id = Text.Required(id, "object");
    }

    public string Type { get; }
    public string Id { get; }
}

/// <summary>What a question is about: a role, a scope or an action.</summary>
public readonly record struct ZitadelSubject
{
    private ZitadelSubject(string kind, string value)
    {
        Kind = kind;
        Value = value;
    }

    public string Kind { get; }
    public string Value { get; }
    public static implicit operator ZitadelSubject(ZitadelRole role) => new("role", role.Value);
    public static implicit operator ZitadelSubject(ZitadelScope scope) => new("scope", scope.Value);
    public static implicit operator ZitadelSubject(ZitadelAction action) => new("action", action.Value);
}

public sealed record ZitadelQuestion(ZitadelPrincipal Principal, ZitadelSubject Subject, ZitadelObjectRef? Object = null, ZitadelTeamId? Team = null);

public sealed record ZitadelAnswer(bool Allowed, string? Reason = null);

public interface IZitadelDecider
{
    /// <summary>The kinds of subject it answers: role, scope or action.</summary>
    IReadOnlyList<string> Answers => ["action"];
    Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default);
}

public sealed class ZitadelRoleDecider : IZitadelDecider
{
    public IReadOnlyList<string> Answers => ["role"];

    public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default) =>
        Task.FromResult<IReadOnlyList<ZitadelAnswer>>([.. questions.Select(q => q.Subject.Kind != "role" ? throw ZitadelAuthException.Config("decider")
            : q.Principal.Holds(ZitadelRole.From(q.Subject.Value), q.Team) ? new ZitadelAnswer(true) : new ZitadelAnswer(false, "role missing"))]);
}

public sealed class ZitadelScopeDecider : IZitadelDecider
{
    public IReadOnlyList<string> Answers => ["scope"];

    public Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default) =>
        Task.FromResult<IReadOnlyList<ZitadelAnswer>>([.. questions.Select(q => q.Subject.Kind != "scope" ? throw ZitadelAuthException.Config("decider")
            : q.Principal.HasScope(ZitadelScope.From(q.Subject.Value)) ? new ZitadelAnswer(true) : new ZitadelAnswer(false, "scope missing"))]);
}

/// <summary>Sends each question to the decider for its kind. Without an answer the decision is no.</summary>
internal sealed class ZitadelPermissions(IReadOnlyList<IZitadelDecider>? deciders = null) : IZitadelDecider
{
    private readonly IReadOnlyList<IZitadelDecider> _deciders = deciders ?? [new ZitadelRoleDecider(), new ZitadelScopeDecider()];

    public IReadOnlyList<string> Answers => [.. _deciders.SelectMany(d => d.Answers)];
    public bool CanAnswer(string kind) => Find(kind) is not null;
    /// <summary>False if the decider of this kind ignores the team of a question.</summary>
    public bool ReadsTeam(string kind) => Find(kind) is not ZitadelScopeDecider;
    private IZitadelDecider? Find(string kind) => _deciders.FirstOrDefault(d => d.Answers.Contains(kind));

    public async Task<IReadOnlyList<ZitadelAnswer>> DecideAsync(IReadOnlyList<ZitadelQuestion> questions, CancellationToken cancellationToken = default)
    {
        var groups = new Dictionary<IZitadelDecider, List<int>>(ReferenceEqualityComparer.Instance);
        for (var index = 0; index < questions.Count; index++)
        {
            var question = questions[index];
            var decider = Find(question.Subject.Kind);
            if (decider is null || (question.Object is not null && question.Subject.Kind != "action")) throw ZitadelAuthException.Config("decider");
            if (!groups.TryGetValue(decider, out var list)) groups[decider] = list = [];
            list.Add(index);
        }
        var answers = questions.Select(_ => new ZitadelAnswer(false, "no answer")).ToArray();
        foreach (var (decider, indexes) in groups)
        {
            var found = await decider.DecideAsync([.. indexes.Select(i => questions[i])], cancellationToken).ConfigureAwait(false);
            if (found.Count != indexes.Count) throw new ZitadelAuthException(ZitadelErrorCode.ServerRefused);
            for (var position = 0; position < indexes.Count; position++)
                answers[indexes[position]] = found[position] is { Allowed: true } yes ? yes : new(false, found[position]?.Reason ?? "no answer");
        }
        return answers;
    }
}
