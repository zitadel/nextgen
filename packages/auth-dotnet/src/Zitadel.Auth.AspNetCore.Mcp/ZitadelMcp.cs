using System.IO.Pipelines;
using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Http;
using Microsoft.AspNetCore.Http.Features;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.AspNetCore;

public static class ZitadelMcpExtensions
{
    /// <summary>
    /// Puts the endpoint in front of the MCP server that serves a path, such as one of MapMcp of the MCP C# SDK.
    /// The caller becomes <see cref="HttpContext.User"/>, so the SDK binds its sessions to it.
    /// </summary>
    public static IApplicationBuilder UseZitadelMcp(this IApplicationBuilder app, string path, Func<Func<HttpRequestMessage,
        CancellationToken, Task<HttpResponseMessage>>, ZitadelMcpEndpoint> create)
    {
        var current = new AsyncLocal<(HttpContext Context, RequestDelegate Next)?>();
        ZitadelMcpEndpoint? endpoint = null;
        endpoint = create((request, cancellationToken) =>
        {
            var (context, next) = current.Value ?? throw new InvalidOperationException("no request to serve");
            return ForwardAsync(context, next, endpoint!.GuardOwner, request, cancellationToken);
        });
        var metadataPath = $"/.well-known/oauth-protected-resource{(path == "/" ? "" : path)}";
        var mount = new PathString(path.TrimEnd('/'));
        var card = mount.Add("/server-card");
        return app.Use(async (context, next) =>
        {
            var requested = context.Request.PathBase.Add(context.Request.Path);
            // Routing answers more spellings than the path itself, so everything under it is gated. The card is public.
            var gated = requested.StartsWithSegments(mount) && !(requested == card && HttpMethods.IsGet(context.Request.Method));
            if (!gated && requested != metadataPath)
            {
                await next(context);
                return;
            }
            current.Value = (context, next);
            var message = HttpMessages.Of(context);
            var answer = await endpoint.HandleAsync(message, context.RequestAborted);
            await HttpMessages.WriteAsync(context, answer);
        });
    }

    /// <summary>Runs the rest of the pipeline and gives its answer back as a message, while it is still written.</summary>
    private static async Task<HttpResponseMessage> ForwardAsync(HttpContext context, RequestDelegate next, object? owner, HttpRequestMessage request,
        CancellationToken cancellationToken)
    {
        var inner = new DefaultHttpContext(new FeatureCollection(context.Features));
        var body = request.Content is null ? [] : await request.Content.ReadAsByteArrayAsync(cancellationToken).ConfigureAwait(false);
        var headers = new HeaderDictionary();
        foreach (var (name, values) in request.Headers.NonValidated) headers[name] = values.ToArray();
        if (request.Content is not null)
            foreach (var (name, values) in request.Content.Headers.NonValidated) headers[name] = values.ToArray();
        headers["host"] = context.Request.Headers.Host;
        headers.ContentLength = request.Content is null ? null : body.Length;
        var original = context.Features.GetRequiredFeature<IHttpRequestFeature>();
        inner.Features.Set<IHttpRequestFeature>(new HttpRequestFeature
        {
            Protocol = original.Protocol,
            Scheme = original.Scheme,
            Method = request.Method.Method,
            PathBase = original.PathBase,
            Path = original.Path,
            QueryString = original.QueryString,
            RawTarget = original.RawTarget,
            Headers = headers,
            Body = new MemoryStream(body),
        });
        // The server must read the forwarded body, not the reader that is cached for the original one.
        inner.Features.Set<IRequestBodyPipeFeature>(new RequestBodyPipeFeature(inner));
        var response = new Response();
        inner.Features.Set<IHttpResponseFeature>(response);
        inner.Features.Set<IHttpResponseBodyFeature>(response);
        inner.RequestServices = context.RequestServices;
        inner.SetEndpoint(context.GetEndpoint());
        inner.Request.RouteValues = context.Request.RouteValues;
        if (request.Options.TryGetValue(ZitadelMcpAuthInfo.Key, out var info))
        {
            inner.User = info.Principal.ToClaimsPrincipal();
            inner.Items[ZitadelMcpAuthInfo.Key.Key] = info;
            inner.Items[ZitadelApplicationExtensions.ContextKey] = new ZitadelGuardContext(info.Principal);
            inner.Items[ZitadelApplicationExtensions.ApprovedKey] = new ZitadelApproval(info.Principal, [owner]);
        }
        _ = Task.Run(async () =>
        {
            try
            {
                await next(inner).ConfigureAwait(false);
                await response.CompleteAsync().ConfigureAwait(false);
            }
            catch (Exception error)
            {
                response.Fail(error);
            }
        }, CancellationToken.None);
        await response.Started.WaitAsync(cancellationToken).ConfigureAwait(false);
        var message = new HttpResponseMessage((System.Net.HttpStatusCode)response.StatusCode) { Content = new StreamContent(response.Reader) };
        foreach (var (name, values) in response.Headers)
            if (!message.Headers.TryAddWithoutValidation(name, (IEnumerable<string?>)values))
                message.Content.Headers.TryAddWithoutValidation(name, (IEnumerable<string?>)values);
        return message;
    }

    /// <summary>The response of the MCP server, written into a pipe.</summary>
    private sealed class Response : Stream, IHttpResponseFeature, IHttpResponseBodyFeature
    {
        private readonly Pipe _pipe = new();
        private readonly TaskCompletionSource _started = new(TaskCreationOptions.RunContinuationsAsynchronously);
        private readonly List<(Func<object, Task>, object)> _starting = [];
        private readonly List<(Func<object, Task>, object)> _completed = [];
        private Stream? _writer;

        public Task Started => _started.Task;
        public Stream Reader => _pipe.Reader.AsStream();

        public int StatusCode { get; set; } = StatusCodes.Status200OK;
        public string? ReasonPhrase { get; set; }
        public IHeaderDictionary Headers { get; set; } = new HeaderDictionary();
        public bool HasStarted => _started.Task.IsCompleted;
        Stream IHttpResponseFeature.Body { get => this; set => throw new NotSupportedException(); }
        Stream IHttpResponseBodyFeature.Stream => this;
        PipeWriter IHttpResponseBodyFeature.Writer => _wrapped ??= PipeWriter.Create(this, new StreamPipeWriterOptions(leaveOpen: true));
        private PipeWriter? _wrapped;
        private Stream Inner => _writer ??= _pipe.Writer.AsStream(leaveOpen: true);

        public void OnStarting(Func<object, Task> callback, object state) => _starting.Add((callback, state));
        public void OnCompleted(Func<object, Task> callback, object state) => _completed.Add((callback, state));
        public void DisableBuffering() { }

        public async Task StartAsync(CancellationToken cancellationToken = default)
        {
            if (HasStarted) return;
            for (var at = _starting.Count - 1; at >= 0; at--) await _starting[at].Item1(_starting[at].Item2).ConfigureAwait(false);
            _started.TrySetResult();
        }

        public async Task SendFileAsync(string path, long offset, long? count, CancellationToken cancellationToken = default)
        {
            await StartAsync(cancellationToken).ConfigureAwait(false);
            await SendFileFallback.SendFileAsync(this, path, offset, count, cancellationToken).ConfigureAwait(false);
        }

        public async Task CompleteAsync()
        {
            if (_wrapped is not null) await _wrapped.FlushAsync().ConfigureAwait(false);
            await StartAsync().ConfigureAwait(false);
            await _pipe.Writer.CompleteAsync().ConfigureAwait(false);
            foreach (var (callback, state) in _completed) await callback(state).ConfigureAwait(false);
        }

        public void Fail(Exception error)
        {
            _started.TrySetException(error);
            _pipe.Writer.Complete(error);
        }

        public override async ValueTask WriteAsync(ReadOnlyMemory<byte> buffer, CancellationToken cancellationToken = default)
        {
            await StartAsync(cancellationToken).ConfigureAwait(false);
            await Inner.WriteAsync(buffer, cancellationToken).ConfigureAwait(false);
        }

        public override Task WriteAsync(byte[] buffer, int offset, int count, CancellationToken cancellationToken) =>
            WriteAsync(buffer.AsMemory(offset, count), cancellationToken).AsTask();

        public override async Task FlushAsync(CancellationToken cancellationToken)
        {
            await StartAsync(cancellationToken).ConfigureAwait(false);
            await Inner.FlushAsync(cancellationToken).ConfigureAwait(false);
        }

        public override bool CanRead => false;
        public override bool CanSeek => false;
        public override bool CanWrite => true;
        public override long Length => throw new NotSupportedException();
        public override long Position { get => throw new NotSupportedException(); set => throw new NotSupportedException(); }
        public override void Flush() => FlushAsync(default).GetAwaiter().GetResult();
        public override int Read(byte[] buffer, int offset, int count) => throw new NotSupportedException();
        public override long Seek(long offset, SeekOrigin origin) => throw new NotSupportedException();
        public override void SetLength(long value) => throw new NotSupportedException();
        public override void Write(byte[] buffer, int offset, int count) => WriteAsync(buffer, offset, count, default).GetAwaiter().GetResult();
    }
}
