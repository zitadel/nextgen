package com.zitadel.auth.servlet;

import com.zitadel.auth.internal.Params;
import jakarta.servlet.ReadListener;
import jakarta.servlet.ServletInputStream;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletRequestWrapper;
import java.io.BufferedReader;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.SequenceInputStream;
import java.io.UncheckedIOException;
import java.nio.charset.Charset;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.Enumeration;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** A request whose body the filter has read: the application reads the same bytes, and the rest. */
final class ReplayedRequest extends HttpServletRequestWrapper {
    private final byte[] read;
    private Body stream;
    private BufferedReader reader;
    private Map<String, String[]> parameters;

    ReplayedRequest(HttpServletRequest request, byte[] read) {
        super(request);
        this.read = read;
    }

    private static final class Body extends ServletInputStream {
        private final InputStream from;
        private boolean finished;

        Body(InputStream from) {
            this.from = from;
        }

        @Override
        public int read() throws IOException {
            int next = from.read();
            finished = next < 0;
            return next;
        }

        @Override
        public int read(byte[] to, int offset, int length) throws IOException {
            int count = from.read(to, offset, length);
            finished = count < 0;
            return count;
        }

        @Override
        public boolean isFinished() {
            return finished;
        }

        @Override
        public boolean isReady() {
            return true;
        }

        @Override
        public void setReadListener(ReadListener listener) {
            try {
                listener.onDataAvailable();
                if (finished) {
                    listener.onAllDataRead();
                }
            } catch (IOException e) {
                listener.onError(e);
            }
        }
    }

    @Override
    public ServletInputStream getInputStream() throws IOException {
        if (stream == null) {
            stream = new Body(new SequenceInputStream(new ByteArrayInputStream(read), super.getInputStream()));
        }
        return stream;
    }

    private Charset charset() {
        String name = getCharacterEncoding();
        return name == null ? StandardCharsets.UTF_8 : Charset.forName(name);
    }

    @Override
    public BufferedReader getReader() throws IOException {
        if (reader == null) {
            reader = new BufferedReader(new InputStreamReader(getInputStream(), charset()));
        }
        return reader;
    }

    // The container cannot parse a form whose body is read, so it is parsed here.
    @Override
    public Map<String, String[]> getParameterMap() {
        if (parameters == null) {
            Map<String, List<String>> all = new LinkedHashMap<>();
            super.getParameterMap().forEach((name, values) -> all.put(name, new ArrayList<>(Arrays.asList(values))));
            String type = getContentType();
            if (getMethod().equals("POST") && type != null && type.startsWith("application/x-www-form-urlencoded")) {
                try {
                    Params form = Params.parse(new String(getInputStream().readAllBytes(), charset()));
                    form.names().forEach(name -> all.computeIfAbsent(name, key -> new ArrayList<>())
                            .addAll(form.all(name)));
                } catch (IOException e) {
                    throw new UncheckedIOException(e);
                }
            }
            Map<String, String[]> out = new LinkedHashMap<>();
            all.forEach((name, values) -> out.put(name, values.toArray(String[]::new)));
            parameters = Collections.unmodifiableMap(out);
        }
        return parameters;
    }

    @Override
    public String getParameter(String name) {
        String[] values = getParameterMap().get(name);
        return values == null ? null : values[0];
    }

    @Override
    public String[] getParameterValues(String name) {
        String[] values = getParameterMap().get(name);
        return values == null ? null : values.clone();
    }

    @Override
    public Enumeration<String> getParameterNames() {
        return Collections.enumeration(getParameterMap().keySet());
    }
}
