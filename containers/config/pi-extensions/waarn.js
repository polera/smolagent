export default function (pi) {
  const baseUrl = process.env.WAARN_BASE_URL || "http://host.docker.internal:4000/v1";
  const apiKey = process.env.WAARN_API_KEY || "waarn";

  pi.registerProvider("waarn", {
    name: "waarn",
    baseUrl,
    apiKey,
    api: "openai-completions",
    models: [
      {
        id: "openrouter-auto",
        name: "OpenRouter Auto (via waarn)",
        reasoning: false,
        input: ["text"],
        cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
        contextWindow: 128000,
        maxTokens: 8192,
      },
      {
        id: "auto",
        name: "waarn Auto Router",
        reasoning: false,
        input: ["text"],
        cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
        contextWindow: 128000,
        maxTokens: 8192,
      },
      {
        id: "gemini-4-hydrogen",
        name: "Gemini 4 Hydrogen",
        reasoning: true,
        input: ["text", "image"],
        cost: { input: 1.5, output: 7.5, cacheRead: 0.075, cacheWrite: 0 },
        contextWindow: 1048576,
        maxTokens: 65536,
      },
      {
        id: "gemini-4-helium",
        name: "Gemini 4 Helium",
        reasoning: true,
        input: ["text", "image"],
        cost: { input: 1.5, output: 7.5, cacheRead: 0.075, cacheWrite: 0 },
        contextWindow: 1048576,
        maxTokens: 65536,
      },
      {
        id: "gemini-4-neon",
        name: "Gemini 4 Neon",
        reasoning: true,
        input: ["text", "image"],
        cost: { input: 3.0, output: 15.0, cacheRead: 0.15, cacheWrite: 0 },
        contextWindow: 1048576,
        maxTokens: 65536,
      },
      {
        id: "claude-sonnet-5-5",
        name: "Claude Sonnet 5.5",
        reasoning: true,
        input: ["text", "image"],
        cost: { input: 2.0, output: 10.0, cacheRead: 0.1, cacheWrite: 2.5 },
        contextWindow: 1000000,
        maxTokens: 128000,
      },
      {
        id: "ergo-1.0",
        name: "Amazon Ergo 1.0",
        reasoning: true,
        input: ["text"],
        cost: { input: 1.0, output: 3.0, cacheRead: 0.03, cacheWrite: 0 },
        contextWindow: 1048576,
        maxTokens: 131072,
      },
    ],
  });
}
