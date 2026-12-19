export const create: () => number;
export const release: (handle: number) => void;
export const network: (handle: number, snapshot: string) => number;
// Resolves with the system TUN parameters derived from the compiled TUN inbound, as JSON:
// {"mtu":number,"addresses":string[],"routes":string[],"dns":string[]}.
export const prepare: (handle: number, request: string) => Promise<string>;
export const start: (handle: number, fd: number) => Promise<void>;
export const traffic: (handle: number) => string;
