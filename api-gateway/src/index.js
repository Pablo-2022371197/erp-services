require("dotenv").config();

const { randomUUID } = require("node:crypto");
const Fastify = require("fastify");
const httpProxy = require("@fastify/http-proxy");
const { getServiceRegistry } = require("./config/services");

function createServer() {
    const app = Fastify({ logger: true });

    const allowedOrigins = (process.env.CORS_ORIGINS ||
        "http://localhost:4200,http://127.0.0.1:4200")
        .split(",")
        .map((origin) => origin.trim())
        .filter(Boolean);

    app.addHook("onRequest", async (request, reply) => {
        const origin = String(request.headers.origin || "").trim();
        if (origin) {
            if (!allowedOrigins.includes(origin)) {
                reply.code(403).send({ message: `Origin no permitido: ${origin}` });
                return;
            }

            reply.header("Access-Control-Allow-Origin", origin);
            reply.header("Access-Control-Allow-Credentials", "true");
            reply.header("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS");
            reply.header("Access-Control-Allow-Headers", "Content-Type, Authorization");
            reply.header("Vary", "Origin");
        }

        if (request.method === "OPTIONS") {
            reply.code(204).send();
            return;
        }

        const incomingCorrelationId = String(request.headers["x-correlation-id"] || "").trim();
        const correlationId = incomingCorrelationId || randomUUID();

        request.correlationId = correlationId;
        request.headers["x-correlation-id"] = correlationId;
        reply.header("X-Correlation-ID", correlationId);

        app.log.info(
            {
                correlationId,
                method: request.method,
                url: request.url,
                hasAuthorization: Boolean(request.headers.authorization),
                hasCookie: Boolean(request.headers.cookie),
            },
            "Gateway request auth snapshot"
        );
    });

    app.addHook("onResponse", async (request, reply) => {
        app.log.info(
            {
                correlationId: request.correlationId || "n/a",
                method: request.method,
                url: request.url,
                statusCode: reply.statusCode,
                hasSetCookie: Boolean(reply.getHeader("set-cookie")),
            },
            "Gateway response snapshot"
        );
    });

    app.get("/health", async () => ({
        status: "ok",
        gateway: "api-gateway",
    }));

    const serviceRegistry = getServiceRegistry();

    app.get("/services", async () => ({
        count: serviceRegistry.length,
        services: serviceRegistry.map((service) => ({
            name: service.name,
            prefix: service.prefix,
            upstream: service.upstream,
            rewritePrefix: service.rewritePrefix,
        })),
    }));

    for (const service of serviceRegistry) {
        app.register(httpProxy, {
            upstream: service.upstream,
            prefix: service.prefix,
            rewritePrefix: service.rewritePrefix,
            http2: false,
            replyOptions: {
                rewriteRequestHeaders: (req, headers) => {
                    const rewritten = { ...headers };

                    if (req.headers.authorization) {
                        rewritten.authorization = req.headers.authorization;
                    }

                    if (req.headers.cookie) {
                        rewritten.cookie = req.headers.cookie;
                    }

                    if (req.correlationId) {
                        rewritten["x-correlation-id"] = req.correlationId;
                    }

                    return rewritten;
                },
                rewriteHeaders: (headers, req) => {
                    const rewritten = { ...headers };

                    // El gateway es la unica fuente de CORS para evitar conflictos
                    // con cabeceras CORS de servicios upstream.
                    delete rewritten["access-control-allow-origin"];
                    delete rewritten["access-control-allow-credentials"];
                    delete rewritten["access-control-allow-methods"];
                    delete rewritten["access-control-allow-headers"];

                    if (req.correlationId) {
                        rewritten["x-correlation-id"] = req.correlationId;
                    }
                    return rewritten;
                },
            },
        });

        app.log.info(
            {
                service: service.name,
                prefix: service.prefix,
                upstream: service.upstream,
                rewritePrefix: service.rewritePrefix,
            },
            "Servicio registrado en gateway"
        );
    }

    return app;
}

async function start() {
    const app = createServer();
    const port = Number(process.env.APP_PORT || process.env.PORT || 3000);
    const host = process.env.APP_HOST || "0.0.0.0";

    try {
        await app.listen({ port, host });
    } catch (error) {
        app.log.error(error, "No se pudo iniciar el API Gateway");
        process.exit(1);
    }
}

start();