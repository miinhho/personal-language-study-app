package io.github.miinhho.study.sync

import org.junit.Assert.assertEquals
import org.junit.Test

class SyncAccessTest {
    @Test fun discoveringAnAccountDoesNotGrantSync() {
        assertEquals(SyncAccess.SETUP, SyncAccess.resolve("", null))
        assertEquals(SyncAccess.SETUP, SyncAccess.resolve("", "first-login"))
        assertEquals(SyncAccess.SETUP, SyncAccess.resolve(" ", " "))
    }

    @Test fun onlyTheConfiguredAccountMaySync() {
        assertEquals(SyncAccess.SIGN_IN, SyncAccess.resolve("owner", null))
        assertEquals(SyncAccess.SIGN_IN, SyncAccess.resolve("owner", "other"))
        assertEquals(SyncAccess.OWNER, SyncAccess.resolve("owner", "owner"))
    }
}
