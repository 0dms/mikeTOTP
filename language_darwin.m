#import <Foundation/Foundation.h>
#include <string.h>

// preferredLanguages lists them, one per line; the caller frees the result.
char *preferredLanguages(void) {
	@autoreleasepool {
		return strdup([NSLocale.preferredLanguages componentsJoinedByString:@"\n"].UTF8String);
	}
}
