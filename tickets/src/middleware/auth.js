const jwt = require("jsonwebtoken");
const { validateAccessToken } = require("../auth/jwt");
const { sendError } = require("../httpx");

const GLOBAL_TICKETS_ADMIN_EMAIL = "admin@erp.com";

function extractAccessToken(request) {
    const cookieToken = request.cookies?.access_token;
    if (typeof cookieToken === "string" && cookieToken.trim() !== "") {
        return {
            token: cookieToken.trim(),
            source: "cookie",
        };
    }

    const authHeader = typeof request.headers.authorization === "string"
        ? request.headers.authorization.trim()
        : "";

    if (!authHeader.startsWith("Bearer ")) {
        return {
            token: "",
            source: "none",
        };
    }

    return {
        token: authHeader.slice("Bearer ".length).trim(),
        source: "authorization",
    };
}

function summarizeToken(token) {
    if (!token) {
        return { length: 0, prefix: "", suffix: "" };
    }

    return {
        length: token.length,
        prefix: token.slice(0, 12),
        suffix: token.slice(-8),
    };
}

function buildAuthFailureReason(error) {
    if (!error) {
        return "unknown_error";
    }

    if (error.name === "TokenExpiredError") {
        return "jwt_expired";
    }

    if (error.name === "NotBeforeError") {
        return "jwt_not_active";
    }

    if (error.name === "JsonWebTokenError") {
        if (error.message === "invalid signature") {
            return "invalid_signature";
        }
        if (error.message === "jwt malformed") {
            return "jwt_malformed";
        }
        if (error.message === "jwt signature is required") {
            return "jwt_signature_required";
        }
        return "jwt_invalid";
    }

    if (error.message === "tipo de token invalido") {
        return "invalid_token_type";
    }

    return "unknown_error";
}

function decodeUnverifiedClaims(token) {
    try {
        const decoded = jwt.decode(token);
        if (!decoded || typeof decoded !== "object") {
            return null;
        }

        return {
            iss: decoded.iss,
            sub: decoded.sub,
            tokenType: decoded.tokenType,
            exp: decoded.exp,
            iat: decoded.iat,
        };
    } catch {
        return null;
    }
}

function hasAnyPermission(userPermissions, requiredPermissions) {
    if (!requiredPermissions || requiredPermissions.length === 0) {
        return true;
    }

    const permissionSet = new Set(
        (userPermissions || [])
            .map((permission) => String(permission || "").trim().toLowerCase())
            .filter(Boolean)
    );

    return requiredPermissions.some((required) =>
        permissionSet.has(String(required || "").trim().toLowerCase())
    );
}

function normalizeEmail(value) {
    return String(value || "").trim().toLowerCase();
}

function isGlobalTicketsAdmin(claims) {
    return normalizeEmail(claims?.email) === GLOBAL_TICKETS_ADMIN_EMAIL;
}

function requireAuth(secret) {
    return async function authPreHandler(request, reply) {
        const { token, source } = extractAccessToken(request);
        if (!token) {
            sendError(reply, 401, 5001, "token no proporcionado");
            return;
        }

        try {
            request.userClaims = validateAccessToken(secret, token);
        } catch (error) {
            request.log.warn(
                {
                    reason: buildAuthFailureReason(error),
                    detail: error.message,
                    source,
                    tokenSummary: summarizeToken(token),
                    unverifiedClaims: decodeUnverifiedClaims(token),
                },
                "Fallo validacion JWT en requireAuth"
            );
            sendError(reply, 401, 5002, "token invalido o expirado");
            return;
        }
    };
}

function requirePermission(secret, requiredPermissions) {
    return async function permissionPreHandler(request, reply) {
        const { token, source } = extractAccessToken(request);
        if (!token) {
            sendError(reply, 401, 5001, "token no proporcionado");
            return;
        }

        let claims;
        try {
            claims = validateAccessToken(secret, token);
        } catch (error) {
            request.log.warn(
                {
                    reason: buildAuthFailureReason(error),
                    detail: error.message,
                    source,
                    tokenSummary: summarizeToken(token),
                    unverifiedClaims: decodeUnverifiedClaims(token),
                },
                "Fallo validacion JWT en requirePermission"
            );
            sendError(reply, 401, 5002, "token invalido o expirado");
            return;
        }

        request.userClaims = claims;

        if (isGlobalTicketsAdmin(claims)) {
            return;
        }

        if (!hasAnyPermission(claims.permissionCodes, requiredPermissions)) {
            sendError(reply, 403, 5003, "permisos insuficientes");
            return;
        }
    };
}

module.exports = {
    requireAuth,
    requirePermission,
    isGlobalTicketsAdmin,
};
