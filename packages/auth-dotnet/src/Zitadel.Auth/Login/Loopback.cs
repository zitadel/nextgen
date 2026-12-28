using System.Net;
using System.Net.Sockets;
using System.Text;

namespace Zitadel.Auth;

/// <summary>The login of a command line tool: the answer comes to a port of this machine.</summary>
public sealed class ZitadelLoopbackLogin(ZitadelLogin login)
{
    public async Task<ZitadelTokenSet> LoginAsync(Func<Uri, Task> open, ZitadelLoginStartOptions? request = null,
        CancellationToken cancellationToken = default)
    {
        using var limit = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
        if (!cancellationToken.CanBeCanceled) limit.CancelAfter(TimeSpan.FromMinutes(5));
        using var listener = new TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        try
        {
            var redirectUrl = $"http://127.0.0.1:{((IPEndPoint)listener.LocalEndpoint).Port}/callback";
            var (location, attempt) = await login.PrepareAsync(request ?? new(), redirectUrl, limit.Token).ConfigureAwait(false);
            try { await open(location).ConfigureAwait(false); }
            catch (Exception cause) { throw new ZitadelAuthException(ZitadelErrorCode.LoginRefused, cause: cause); }
            var parameters = await AnswerAsync(listener, attempt.State, limit.Token).ConfigureAwait(false);
            var (set, _) = await login.AcceptAsync(parameters, attempt, redirectUrl, limit.Token).ConfigureAwait(false);
            return set;
        }
        catch (OperationCanceledException cause)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.TryAgain, cause: cause);
        }
        finally
        {
            listener.Stop();
        }
    }

    private static async Task<List<KeyValuePair<string, string>>> AnswerAsync(TcpListener listener, string state, CancellationToken cancellationToken)
    {
        while (true)
        {
            using var client = await listener.AcceptTcpClientAsync(cancellationToken).ConfigureAwait(false);
            await using var stream = client.GetStream();
            using var reading = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
            // A connection that sends nothing does not block the login.
            reading.CancelAfter(TimeSpan.FromSeconds(10));
            try
            {
                var buffer = new byte[16 * 1024];
                var length = 0;
                while (length < buffer.Length && !buffer.AsSpan(0, length).Contains((byte)'\n'))
                {
                    var read = await stream.ReadAsync(buffer.AsMemory(length), reading.Token).ConfigureAwait(false);
                    if (read == 0) break;
                    length += read;
                }
                var line = Encoding.ASCII.GetString(buffer, 0, length).Split('\r', '\n')[0].Split(' ');
                List<KeyValuePair<string, string>>? parameters = null;
                if (line.Length > 1 && line[1].StartsWith("/callback?", StringComparison.Ordinal))
                {
                    var query = Query.Parse(line[1]["/callback".Length..]);
                    // Other requests to the port do not end the login.
                    if (query.Get("state") == state) parameters = query;
                }
                var text = parameters is null ? "" : "You can close this window and return to the terminal.\n";
                var head = $"HTTP/1.1 {(parameters is null ? "404 Not Found" : "200 OK")}\r\ncontent-type: text/plain\r\ncontent-length: {text.Length}\r\nconnection: close\r\n\r\n";
                await stream.WriteAsync(Encoding.ASCII.GetBytes(head + text), reading.Token).ConfigureAwait(false);
                if (parameters is not null) return parameters;
            }
            catch (Exception error) when (error is IOException or OperationCanceledException && !cancellationToken.IsCancellationRequested)
            {
                // The next connection.
            }
        }
    }
}
