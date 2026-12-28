import { Toaster } from "@trieoh/ui-solid";
import { onSettled } from "solid-js";
import { createRouter, RouterProvider } from "@tanstack/solid-router";
import { routeTree } from "./routeTree.gen";
import "./App.css";

const router = createRouter({ routeTree, defaultPreload: "intent" });
declare module "@tanstack/solid-router" {
  interface Register {
    router: typeof router;
  }
}
export default function App() {
  onSettled(() => {
    document.getElementById("boot")?.remove();
  });

  return (
    <>
      <RouterProvider router={router} />
      <Toaster />
    </>
  );
}
