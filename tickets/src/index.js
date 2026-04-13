const Fastify = require("fastify");
const fastifyCookie = require("@fastify/cookie");

const { loadConfig } = require("./config");
const { createPool, ensureSchema } = require("./db");
const registerTicketRoutes = require("./routes/tickets");

async function buildServer() {
    const config = loadConfig();

    const app = Fastify({ logger: true });
    const pool = createPool(config.db);

    await app.register(fastifyCookie);

    app.get("/health", async () => ({
        status: "ok",
        service: "tickets-service",
    }));

    await ensureSchema(pool);

    await app.register(registerTicketRoutes, {
        pool,
        jwtSecret: config.jwt.secret,
    });

    app.addHook("onClose", async () => {
        await pool.end();
    });

    return { app, config };
}

async function start() {
    try {
        const { app, config } = await buildServer();
        await app.listen({
            port: config.app.port,
            host: config.app.host,
        });

        app.log.info(
            {
                host: config.app.host,
                port: config.app.port,
                issuer: config.jwt.issuer,
            },
            "Tickets service escuchando"
        );
    } catch (error) {
        console.error("No se pudo iniciar tickets-service:", error);
        process.exit(1);
    }
}

start();
