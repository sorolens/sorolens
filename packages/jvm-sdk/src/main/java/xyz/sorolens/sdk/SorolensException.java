package xyz.sorolens.sdk;

import java.util.Optional;

/** A non-2xx response from the Sorolens API. */
public class SorolensException extends RuntimeException {

    private final int statusCode;
    private final String body;
    private final String requestId;

    public SorolensException(int statusCode, String message, String body) {
        this(statusCode, message, body, null);
    }

    public SorolensException(int statusCode, String message, String body, String requestId) {
        super(message);
        this.statusCode = statusCode;
        this.body = body;
        this.requestId = (requestId == null || requestId.isBlank()) ? null : requestId;
    }

    public int statusCode() {
        return statusCode;
    }

    public String body() {
        return body;
    }

    /** Optional API request identifier from the {@code X-Request-Id} response header. */
    public Optional<String> requestId() {
        return Optional.ofNullable(requestId);
    }

    /** True when retrying the same request cannot succeed (401, 403, other 4xx). */
    public boolean isPermanent() {
        return statusCode >= 400 && statusCode < 500 && statusCode != 408 && statusCode != 429;
    }
}
