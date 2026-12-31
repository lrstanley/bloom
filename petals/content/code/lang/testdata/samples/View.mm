// c
#import <UIKit/UIKit.h>
@interface View : UIView
@property (nonatomic, strong) NSString *name;
- (void)draw:(CGRect)rect;
@end
@implementation View
- (void)draw:(CGRect)rect { NSLog(@"hi %@", self.name); if (YES) return; }
@end
