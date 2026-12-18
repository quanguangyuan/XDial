package com.xd.xdial.android;

import android.annotation.TargetApi;
import android.net.DnsResolver;
import android.net.Network;
import android.os.Build;
import android.os.CancellationSignal;
import java.net.InetAddress;
import java.net.UnknownHostException;
import java.util.Arrays;
import java.util.List;
import java.util.Objects;
import java.util.concurrent.Future;
import java.util.concurrent.SynchronousQueue;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import libbox.AndroidLookupCancel;
import libbox.AndroidServerAnswer;
import libbox.AndroidServerResolver;

/** Resolve only the VPN endpoint on the captured network, even with a live TUN. */
final class VpnServerResolver implements AndroidServerResolver {
    private final Network network;

    VpnServerResolver(Network captured) {
        // DnsResolver treats null as the default network, which may be our VPN.
        network = Objects.requireNonNull(captured);
    }

    @Override public AndroidLookupCancel lookupIPv4(String host, AndroidServerAnswer answer) {
        try {
            if (Build.VERSION.SDK_INT >= 29) return Api29.query(network, host, answer);
            return Legacy.query(network, host, answer);
        } catch (RuntimeException unavailable) {
            // Includes synchronous submission errors and an exhausted legacy pool.
            answer.failure(false);
            return () -> {};
        }
    }

    private static void complete(AndroidServerAnswer answer, List<InetAddress> addresses) {
        StringBuilder result = new StringBuilder();
        for (InetAddress address : addresses) {
            if (result.length() > 0) result.append(' ');
            result.append(address.getHostAddress());
        }
        answer.success(result.toString());
    }

    @TargetApi(29)
    private static final class Api29 {
        static AndroidLookupCancel query(Network network, String host, AndroidServerAnswer answer) {
            CancellationSignal signal = new CancellationSignal();
            DnsResolver.getInstance().query(network, host, DnsResolver.TYPE_A, DnsResolver.FLAG_EMPTY,
                    Runnable::run, signal, new DnsResolver.Callback<List<InetAddress>>() {
                        @Override public void onAnswer(List<InetAddress> addresses, int rcode) {
                            if (rcode == 0) complete(answer, addresses);
                            else answer.failure(rcode == 3); // NXDOMAIN
                        }
                        @Override public void onError(DnsResolver.DnsException error) {
                            answer.failure(false);
                        }
                    });
            return signal::cancel;
        }
    }

    private static final class Legacy {
        // getAllByName may outlive interruption. Bound outstanding calls across
        // retries and never queue a lookup behind a stalled network.
        private static final ThreadPoolExecutor pool = new ThreadPoolExecutor(
                0, 2, 30, TimeUnit.SECONDS, new SynchronousQueue<>());

        static AndroidLookupCancel query(Network network, String host, AndroidServerAnswer answer) {
            Future<?> task = pool.submit(() -> {
                try {
                    complete(answer, Arrays.asList(network.getAllByName(host)));
                } catch (UnknownHostException | RuntimeException unavailable) {
                    // Older Android cannot reliably distinguish NXDOMAIN from a timeout.
                    answer.failure(false);
                }
            });
            return () -> task.cancel(true);
        }
    }
}
