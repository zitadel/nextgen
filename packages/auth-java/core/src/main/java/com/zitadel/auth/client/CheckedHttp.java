package com.zitadel.auth.client;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Deadline;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttp;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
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
import javax.net.ssl.SSLParameters;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;

/**
 * One HTTPS request to the address that was checked, so that a second DNS answer cannot move the
 * connection to a private network. It follows no redirect and uses no proxy.
 */
final class CheckedHttp implements ZitadelHttp {
    private static ZitadelAuthException refused() {
        return new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
    }

    /** The address of a host whose every address is public. */
    static InetAddress publicAddress(String host) {
        try {
            InetAddress[] found = InetAddress.getAllByName(host);
            for (InetAddress one : found) {
                if (PrivateAddresses.isPrivate(one.getHostAddress().replaceFirst("%.*$", ""))) {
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
        URI url = request.url();
        if (!"https".equalsIgnoreCase(url.getScheme())) {
            throw refused();
        }
        String host = url.getHost().replaceAll("^\\[|]$", "");
        int port = url.getPort() < 0 ? 443 : url.getPort();
        long deadline = System.nanoTime() + timeout.toNanos();
        int millis = (int) Math.max(1, Math.min(Integer.MAX_VALUE, timeout.toMillis()));
        Socket plain = new Socket();
        return Deadline.within(timeout, plain, () -> {
            plain.connect(new InetSocketAddress(publicAddress(host), port), millis);
            plain.setSoTimeout(millis);
            try (SSLSocket socket = (SSLSocket) ((SSLSocketFactory) SSLSocketFactory.getDefault())
                    .createSocket(plain, host, port, true)) {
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
                return read(socket.getInputStream(), request.method(), deadline);
            }
        });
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

    static ZitadelHttpResponse read(InputStream in, String method, long deadline) throws IOException {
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
        ByteArrayOutputStream body = new ByteArrayOutputStream();
        if (!method.equals("HEAD") && status != 204 && status != 304) {
            if (String.join(",", headers.getOrDefault("transfer-encoding", List.of())).toLowerCase(Locale.ROOT)
                    .contains("chunked")) {
                while (true) {
                    String size = line(in).split(";", 2)[0].strip();
                    if (!size.matches("[0-9a-fA-F]{1,7}")) {
                        throw new IOException("Not a chunk.");
                    }
                    int length = Integer.parseInt(size, 16);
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
