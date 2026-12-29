package io.github.miinhho.study.sync

import org.junit.Assert.assertEquals
import org.junit.Test

class SyncAccessTest {
    @Test fun missingOwnerDisablesSignInEvenForAnExistingSession() {
        assertEquals(SyncAccess.DISABLED, SyncAccess.resolve("", null))
        assertEquals(SyncAccess.DISABLED, SyncAccess.resolve("", "first-login"))
        assertEquals(SyncAccess.DISABLED, SyncAccess.resolve(" ", " "))
    }

    @Test fun onlyTheConfiguredAccountMaySync() {
        assertEquals(SyncAccess.SIGN_IN, SyncAccess.resolve("owner", null))
        assertEquals(SyncAccess.SIGN_IN, SyncAccess.resolve("owner", "other"))
        assertEquals(SyncAccess.OWNER, SyncAccess.resolve("owner", "owner"))
    }
}
