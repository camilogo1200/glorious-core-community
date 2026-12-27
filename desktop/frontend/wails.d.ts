declare module '*/wails/runtime.js' {
  export const Call: { ByName<T>(name: string, ...args: unknown[]): Promise<T> };
}
