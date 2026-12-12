import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import RebootHostButton from "../../components/patching/RebootHostButton";

const toast = { success: vi.fn(), error: vi.fn() };
vi.mock("../../contexts/ToastContext", () => ({
	useToast: () => toast,
}));

const renderButton = (props) => {
	const queryClient = new QueryClient({
		defaultOptions: { mutations: { retry: false } },
	});
	return render(
		<QueryClientProvider client={queryClient}>
			<RebootHostButton hostName="web-01" {...props} />
		</QueryClientProvider>,
	);
};

describe("RebootHostButton", () => {
	it("asks for confirmation before sending the reboot", async () => {
		const request = vi.fn().mockResolvedValue({ ok: true });
		renderButton({ request });
		fireEvent.click(screen.getByRole("button", { name: /reboot now/i }));
		expect(request).not.toHaveBeenCalled();
		expect(screen.getByText("Reboot web-01?")).toBeInTheDocument();
		fireEvent.click(screen.getByRole("button", { name: /^reboot$/i }));
		await waitFor(() => expect(request).toHaveBeenCalledTimes(1));
		await waitFor(() =>
			expect(screen.queryByText("Reboot web-01?")).not.toBeInTheDocument(),
		);
		expect(toast.success).toHaveBeenCalled();
	});

	it("shows the server error and keeps the dialog open", async () => {
		const request = vi.fn().mockRejectedValue({
			response: { data: { error: "The agent is not connected" } },
		});
		renderButton({ request });
		fireEvent.click(screen.getByRole("button", { name: /reboot now/i }));
		fireEvent.click(screen.getByRole("button", { name: /^reboot$/i }));
		expect(
			await screen.findByText("The agent is not connected"),
		).toBeInTheDocument();
		expect(screen.getByText("Reboot web-01?")).toBeInTheDocument();
	});

	it("is disabled with a reason when the agent is offline", () => {
		renderButton({
			request: vi.fn(),
			disabled: true,
			disabledReason: "Agent is not connected",
		});
		const button = screen.getByRole("button", { name: /reboot now/i });
		expect(button).toBeDisabled();
		expect(button).toHaveAttribute("title", "Agent is not connected");
	});
});
