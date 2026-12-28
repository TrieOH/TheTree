import { createFileRoute } from "@tanstack/solid-router";
import { HomePage } from "@/features/home/HomePage";
export const Route = createFileRoute("/")({ component: HomePage });
