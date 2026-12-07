import { packageRootFrom } from './bin-resolver.ts';
import { register } from './adapter.ts';
export { register };
export default function frontendCraft(host: Parameters<typeof register>[0]) {
  register(host, packageRootFrom(import.meta.url));
}
