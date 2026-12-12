import { useMutation, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Power, RefreshCw, X } from "lucide-react";
import { useState } from "react";
import { useToast } from "../../contexts/ToastContext";
import ModalPortal from "../ui/ModalPortal";

/**
 * "Reboot now" button with a confirmation dialog. The caller passes the
 * request (patchingAPI.rebootRun / rebootHost); the agent reboots the host
 * about a minute after accepting it.
 */
const RebootHostButton = ({
	hostName,
	request,
	disabled = false,
	disabledReason,
	requestedAt,
	className = "btn-outline",
}) => {
	const queryClient = useQueryClient();
	const toast = useToast();
	const [open, setOpen] = useState(false);
	const [error, setError] = useState(null);

	const mutation = useMutation({
		mutationFn: request,
		onSuccess: () => {
			queryClient.invalidateQueries({ queryKey: ["patching-run"] });
			queryClient.invalidateQueries({ queryKey: ["patching-runs"] });
			queryClient.invalidateQueries({ queryKey: ["host"] });
		},
	});

	const handleConfirm = async () => {
		setError(null);
		try {
			await mutation.mutateAsync();
			setOpen(false);
			toast.success("Reboot sent — the host restarts in about a minute");
		} catch (err) {
			setError(
				err?.response?.data?.error || err?.message || "Failed to reboot host",
			);
		}
	};

	const close = () => {
		if (!mutation.isPending) setOpen(false);
	};

	const title = disabled
		? disabledReason
		: requestedAt
			? `Reboot already requested at ${new Date(requestedAt).toLocaleString()}`
			: "Reboot the host to finish installing updates";

	return (
		<>
			<button
				type="button"
				onClick={() => {
					setError(null);
					setOpen(true);
				}}
				disabled={disabled || mutation.isPending}
				title={title}
				className={`${className} inline-flex items-center gap-1.5 text-sm whitespace-nowrap disabled:opacity-50 disabled:cursor-not-allowed`}
			>
				<Power className="h-4 w-4" />
				Reboot now
			</button>
			{open && (
				<ModalPortal>
					<div className="fixed inset-0 bg-black/50 flex items-center justify-center z-[120] p-4">
						<button
							type="button"
							onClick={close}
							className="fixed inset-0 cursor-default"
							aria-label="Close"
						/>
						<div
							role="dialog"
							aria-modal="true"
							className="bg-white dark:bg-secondary-800 rounded-lg shadow-xl max-w-md w-full mx-4 relative z-10"
						>
							<div className="px-6 py-4 border-b border-secondary-200 dark:border-secondary-600 flex items-center justify-between">
								<h3 className="text-lg font-medium text-secondary-900 dark:text-white flex items-center gap-3">
									<span className="w-10 h-10 bg-warning-100 dark:bg-warning-900 rounded-full flex items-center justify-center flex-shrink-0">
										<AlertTriangle className="h-5 w-5 text-warning-600 dark:text-warning-400" />
									</span>
									Reboot {hostName || "this host"}?
								</h3>
								<button
									type="button"
									onClick={close}
									disabled={mutation.isPending}
									className="p-1 rounded hover:bg-secondary-100 dark:hover:bg-secondary-700 text-secondary-400 hover:text-secondary-600 disabled:opacity-50"
									aria-label="Close dialog"
								>
									<X className="h-5 w-5" />
								</button>
							</div>
							<div className="px-6 py-4 space-y-3">
								<p className="text-sm text-secondary-600 dark:text-white/80">
									The agent schedules a reboot about one minute from now.
									Services on the host will be unavailable until it is back, and
									logged-in users are disconnected.
								</p>
								{requestedAt && (
									<p className="text-sm text-warning-700 dark:text-warning-300">
										A reboot was already requested at{" "}
										{new Date(requestedAt).toLocaleString()}.
									</p>
								)}
								{error && (
									<div className="p-3 bg-danger-50 dark:bg-danger-900/40 border border-danger-300 dark:border-danger-700 rounded-md text-sm text-danger-700 dark:text-danger-200">
										{error}
									</div>
								)}
							</div>
							<div className="px-6 py-4 border-t border-secondary-200 dark:border-secondary-600 flex justify-end gap-3">
								<button
									type="button"
									onClick={close}
									disabled={mutation.isPending}
									className="btn-outline min-h-[44px] disabled:opacity-50"
								>
									Cancel
								</button>
								<button
									type="button"
									onClick={handleConfirm}
									disabled={mutation.isPending}
									className="btn-danger inline-flex items-center gap-1.5 min-h-[44px] disabled:opacity-50"
								>
									{mutation.isPending ? (
										<RefreshCw className="h-4 w-4 animate-spin" />
									) : (
										<Power className="h-4 w-4" />
									)}
									{mutation.isPending ? "Sending…" : "Reboot"}
								</button>
							</div>
						</div>
					</div>
				</ModalPortal>
			)}
		</>
	);
};

export default RebootHostButton;
