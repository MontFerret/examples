import { z } from "zod";

const Item = z.object({ sku: z.string(), stock: z.number() });

export async function fetchItems() {
  const response = await fetch("/api/items");
  // FIXME: handle HTTP errors
  return z.array(Item).parse(await response.json());
}
