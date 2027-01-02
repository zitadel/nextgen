using Microsoft.AspNetCore.Http;
using Microsoft.AspNetCore.Http.Features;

namespace Zitadel.Auth.AspNetCore;

/// <summary>Translates between ASP.NET Core and the messages that the library reads.</summary>
internal static class HttpMessages
{
    private static readonly object Key = new();

    /// <summary>One message for each request, so the session is opened only once.</summary>
    public static HttpRequestMessage Of(HttpContext context)
    {
        if (context.Items.TryGetValue(Key, out var found) && found is HttpRequestMessage known) return known;
        var request = context.Request;
        // A Host header with these would change the address that is read from it.
        if (request.Host.Value?.AsSpan().IndexOfAny("/?#\\@") >= 0) throw new BadHttpRequestException("invalid host");
        // The path as it was sent, so that the checks of the proxy see its escapes.
        var target = context.Features.Get<IHttpRequestFeature>()?.RawTarget;
        if (string.IsNullOrEmpty(target) || target[0] != '/') target = $"{request.PathBase}{request.Path}{request.QueryString}";
        var message = new HttpRequestMessage(new HttpMethod(request.Method), new Uri($"{request.Scheme}://{request.Host}{target}"));
        var hasBody = context.Features.Get<IHttpRequestBodyDetectionFeature>()?.CanHaveBody
            ?? (request.ContentLength > 0 || request.Headers.ContainsKey("transfer-encoding"));
        if (hasBody)
        {
            request.EnableBuffering();
            message.Content = new StreamContent(new Rewound(request.Body));
        }
        foreach (var (name, values) in request.Headers)
        {
            if (name.StartsWith(':')) continue;
            if (!message.Headers.TryAddWithoutValidation(name, (IEnumerable<string?>)values))
                message.Content?.Headers.TryAddWithoutValidation(name, (IEnumerable<string?>)values);
        }
        if (context.Connection.RemoteIpAddress is { } address)
            message.Options.Set(ZitadelHostedProxy.PeerAddress, (address.IsIPv4MappedToIPv6 ? address.MapToIPv4() : address).ToString());
        context.Items[Key] = message;
        return message;
    }

    public static async Task WriteAsync(HttpContext context, HttpResponseMessage response)
    {
        using (response)
        {
            context.Response.StatusCode = (int)response.StatusCode;
            foreach (var (name, values) in response.Headers.NonValidated.Concat(response.Content.Headers.NonValidated))
                context.Response.Headers.Append(name, values.ToArray());
            // Kestrel sets these itself.
            context.Response.Headers.Remove("transfer-encoding");
            var stream = await response.Content.ReadAsStreamAsync(context.RequestAborted).ConfigureAwait(false);
            var buffer = new byte[16 * 1024];
            int read;
            while ((read = await stream.ReadAsync(buffer, context.RequestAborted).ConfigureAwait(false)) > 0)
            {
                await context.Response.Body.WriteAsync(buffer.AsMemory(0, read), context.RequestAborted).ConfigureAwait(false);
                await context.Response.Body.FlushAsync(context.RequestAborted).ConfigureAwait(false);
            }
        }
    }

    /// <summary>Reads the buffered body from its start and leaves it open for the application.</summary>
    private sealed class Rewound(Stream inner) : Stream
    {
        private long _at;
        public override bool CanRead => true;
        public override bool CanSeek => false;
        public override bool CanWrite => false;
        public override long Length => throw new NotSupportedException();
        public override long Position { get => _at; set => throw new NotSupportedException(); }
        public override async ValueTask<int> ReadAsync(Memory<byte> buffer, CancellationToken cancellationToken = default)
        {
            inner.Position = _at;
            var read = await inner.ReadAsync(buffer, cancellationToken).ConfigureAwait(false);
            _at = inner.Position;
            inner.Position = 0;
            return read;
        }
        public override Task<int> ReadAsync(byte[] buffer, int offset, int count, CancellationToken cancellationToken) =>
            ReadAsync(buffer.AsMemory(offset, count), cancellationToken).AsTask();
        public override int Read(byte[] buffer, int offset, int count) => ReadAsync(buffer, offset, count, default).GetAwaiter().GetResult();
        public override void Flush() { }
        public override long Seek(long offset, SeekOrigin origin) => throw new NotSupportedException();
        public override void SetLength(long value) => throw new NotSupportedException();
        public override void Write(byte[] buffer, int offset, int count) => throw new NotSupportedException();
    }
}
