package com.zitadel.auth.client;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Deadline;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.io.ByteArrayOutputStream;
import java.io.Closeable;
import java.io.IOException;
import java.io.InputStream;
import java.net.Inet6Address;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URI;
import java.net.UnknownHostException;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.BiConsumer;
import javax.net.ssl.SSLParameters;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;
/**
 * One HTTPS request to the address that was checked, so that a second DNS answer cannot move the
 * connection to a private network. It follows no redirect and uses no proxy.
 */
final class Address implements ZitadelHttpClient {
    // IPv4 ranges from the special-purpose registry of IANA, as address and prefix length.
    private static final String[] SPECIAL = {"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
        "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
        "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3"};
    private static long ipv4(String text) {
        String[] parts = text.split("\\.", -1);
        if (parts.length != 4) {
            return -1;
        }
        long out = 0;
        for (String part : parts) {
            if (!part.matches("\\d{1,3}") || Integer.parseInt(part) > 255) {
                return -1;
            }
            out = out * 256 + Integer.parseInt(part);
        }
        return out;
    }
    /** True also for anything that is not an IP address. It never looks a name up. */
    static boolean isPrivate(String address) {
        long four = ipv4(address);
        if (four >= 0) {
            for (String range : SPECIAL) {
                String[] parts = range.split("/");
                int shift = 32 - Integer.parseInt(parts[1]);
                if (four >>> shift == ipv4(parts[0]) >>> shift) {
                    return true;
                }
            }
            return false;
        }
        if (address.indexOf(':') < 0 || !address.matches("[0-9a-fA-F:.]+")) {
            return true;
        }
        InetAddress six;
        try {
            six = InetAddress.getByName("[" + address + "]");
        } catch (UnknownHostException e) {
            return true;
        }
        if (!(six instanceof Inet6Address)) {
            return true;
        }
        byte[] raw = six.getAddress();
        int first = (raw[0] & 0xff) << 8 | raw[1] & 0xff;
        int second = (raw[2] & 0xff) << 8 | raw[3] & 0xff;
        // Only 2000::/3 is public, without protocol assignments, documentation and 6to4.
        return first < 0x2000 || first > 0x3fff || (first == 0x2001 && (second < 0x200 || second == 0xdb8))
                || first == 0x2002 || (first == 0x3fff && second < 0x1000);
    }
    private static ZitadelAuthException refused() {
        return new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
    }
    /** The address of a host whose every address is public. */
    static InetAddress publicAddress(String host) {
        try {
            InetAddress[] found = InetAddress.getAllByName(host);
            for (InetAddress one : found) {
                if (isPrivate(one.getHostAddress().replaceFirst("%.*$", ""))) {
                    throw refused();
                }
            }
            if (found.length == 0) {
                throw refused();
            }
            return found[0];
        } catch (UnknownHostException e) {
            throw refused();
        }
    }
    @Override
    public ZitadelHttpResponse send(ZitadelHttpRequest request, Duration timeout) throws IOException {
        long deadline = System.nanoTime() + timeout.toNanos();
        Socket plain = new Socket();
        return Deadline.within(timeout, plain,
                () -> read(exchange(plain, request, timeout), request.method(), deadline));
    }
    @Override
    public ZitadelHttpResponse stream(ZitadelHttpRequest request, Duration timeout,
            BiConsumer<ZitadelHttpResponse, InputStream> reader) throws IOException {
        long deadline = System.nanoTime() + timeout.toNanos();
        AtomicBoolean streaming = new AtomicBoolean();
        try (Socket plain = new Socket()) {
            Closeable abort = () -> {
                if (!streaming.get()) {
                    plain.close();
                }
            };
            AtomicReference<InputStream> answer = new AtomicReference<>();
            ZitadelHttpResponse found = Deadline.within(timeout, abort, () -> {
                InputStream in = exchange(plain, request, timeout);
                Head head = head(in);
                if (head.status() != 200) {
                    return rest(in, request.method(), head, deadline);
                }
                answer.set(in);
                streaming.set(true);
                return new ZitadelHttpResponse(head.status(), head.headers(), null);
            });
            if (found.status() == 200) {
                plain.setSoTimeout(0);
                reader.accept(found, body(answer.get(), found.headers(), plain));
            }
            return found;
        }
    }
    /** Connects to the checked address, sends the request and gives the stream of the answer. */
    private static InputStream exchange(Socket plain, ZitadelHttpRequest request, Duration timeout)
            throws IOException {
        URI url = request.url();
        if (!"https".equalsIgnoreCase(url.getScheme())) {
            throw refused();
        }
        String host = url.getHost().replaceAll("^\\[|]$", "");
        int port = url.getPort() < 0 ? 443 : url.getPort();
        int millis = (int) Math.max(1, Math.min(Integer.MAX_VALUE, timeout.toMillis()));
        plain.connect(new InetSocketAddress(publicAddress(host), port), millis);
        plain.setSoTimeout(millis);
        SSLSocket socket = (SSLSocket) ((SSLSocketFactory) SSLSocketFactory.getDefault())
                .createSocket(plain, host, port, true);
        SSLParameters parameters = socket.getSSLParameters();
        parameters.setEndpointIdentificationAlgorithm("HTTPS");
        socket.setSSLParameters(parameters);
        String query = url.getRawQuery() == null ? "" : "?" + url.getRawQuery();
        StringBuilder head = new StringBuilder(request.method()).append(' ').append(Urls.path(url))
                .append(query).append(" HTTP/1.1\r\nhost: ").append(Urls.host(url))
                .append("\r\nconnection: close\r\naccept-encoding: identity\r\n");
        for (var header : request.headers().entrySet()) {
            String name = header.getKey().toLowerCase(Locale.ROOT);
            if (List.of("host", "connection", "content-length", "accept-encoding", "transfer-encoding")
                    .contains(name)) {
                continue;
            }
            for (String value : header.getValue()) {
                if ((name + value).chars().anyMatch(c -> c == '\r' || c == '\n' || c == 0)) {
                    throw refused();
                }
                head.append(name).append(": ").append(value).append("\r\n");
            }
        }
        byte[] body = request.body();
        head.append("content-length: ").append(body.length).append("\r\n\r\n");
        socket.getOutputStream().write(head.toString().getBytes(StandardCharsets.ISO_8859_1));
        socket.getOutputStream().write(body);
        socket.getOutputStream().flush();
        return socket.getInputStream();
    }
    /** The body of an answer without a limit; closing it closes the connection. */
    static InputStream body(InputStream in, Map<String, List<String>> headers, Closeable connection) {
        boolean chunked = chunked(headers);
        return new InputStream() {
            private int left;
            private boolean started;
            private boolean ended;
            @Override
            public int read() throws IOException {
                byte[] one = new byte[1];
                return read(one, 0, 1) < 0 ? -1 : one[0] & 0xff;
            }
            @Override
            public int read(byte[] buffer, int offset, int length) throws IOException {
                if (!chunked) {
                    return in.read(buffer, offset, length);
                }
                if (ended) {
                    return -1;
                }
                if (left == 0) {
                    if (started) {
                        line(in);
                    }
                    started = true;
                    left = chunk(in);
                    if (left == 0) {
                        ended = true;
                        return -1;
                    }
                }
                int read = in.read(buffer, offset, Math.min(length, left));
                if (read < 0) {
                    throw new IOException("The answer is cut off.");
                }
                left -= read;
                return read;
            }
            @Override
            public void close() throws IOException {
                connection.close();
            }
        };
    }
    private static boolean chunked(Map<String, List<String>> headers) {
        return String.join(",", headers.getOrDefault("transfer-encoding", List.of())).toLowerCase(Locale.ROOT)
                .contains("chunked");
    }
    private static int chunk(InputStream in) throws IOException {
        String size = line(in).split(";", 2)[0].strip();
        if (!size.matches("[0-9a-fA-F]{1,7}")) {
            throw new IOException("Not a chunk.");
        }
        return Integer.parseInt(size, 16);
    }
    private static String line(InputStream in) throws IOException {
        StringBuilder out = new StringBuilder();
        for (int c = in.read(); c != '\n'; c = in.read()) {
            if (c < 0 || out.length() > 16_384) {
                throw new IOException("The answer is cut off.");
            }
            if (c != '\r') {
                out.append((char) c);
            }
        }
        return out.toString();
    }
    private static void copy(InputStream in, ByteArrayOutputStream out, long length, long deadline)
            throws IOException {
        byte[] buffer = new byte[8192];
        long left = length;
        while (left != 0) {
            int read = in.read(buffer, 0, left < 0 ? buffer.length : (int) Math.min(buffer.length, left));
            if (read < 0) {
                if (left > 0) {
                    throw new IOException("The answer is cut off.");
                }
                return;
            }
            out.write(buffer, 0, read);
            left -= left > 0 ? read : 0;
            if (out.size() > MAX_ANSWER || System.nanoTime() > deadline) {
                throw new IOException("The answer is too large or too slow.");
            }
        }
    }
    private record Head(int status, Map<String, List<String>> headers) {
    }
    static ZitadelHttpResponse read(InputStream in, String method, long deadline) throws IOException {
        return rest(in, method, head(in), deadline);
    }
    private static Head head(InputStream in) throws IOException {
        int status;
        Map<String, List<String>> headers = new LinkedHashMap<>();
        do {
            String[] first = line(in).split(" ", 3);
            if (first.length < 2 || !first[1].matches("\\d{3}")) {
                throw new IOException("Not an HTTP answer.");
            }
            status = Integer.parseInt(first[1]);
            headers.clear();
            int count = 0;
            for (String header = line(in); !header.isEmpty(); header = line(in)) {
                int colon = header.indexOf(':');
                if (colon < 1 || ++count > 200) {
                    throw new IOException("Not an HTTP answer.");
                }
                headers.computeIfAbsent(header.substring(0, colon).toLowerCase(Locale.ROOT), k -> new ArrayList<>())
                        .add(header.substring(colon + 1).strip());
            }
        } while (status < 200);
        return new Head(status, headers);
    }
    private static ZitadelHttpResponse rest(InputStream in, String method, Head head, long deadline)
            throws IOException {
        int status = head.status();
        Map<String, List<String>> headers = head.headers();
        ByteArrayOutputStream body = new ByteArrayOutputStream();
        if (!method.equals("HEAD") && status != 204 && status != 304) {
            if (chunked(headers)) {
                while (true) {
                    int length = chunk(in);
                    if (length == 0) {
                        break;
                    }
                    copy(in, body, length, deadline);
                    line(in);
                }
            } else {
                List<String> length = headers.get("content-length");
                if (length != null && !length.get(0).matches("\\d{1,15}")) {
                    throw new IOException("Not a length.");
                }
                copy(in, body, length == null ? -1 : Long.parseLong(length.get(0)), deadline);
            }
        }
        return new ZitadelHttpResponse(status, headers, body.toByteArray());
    }
}
